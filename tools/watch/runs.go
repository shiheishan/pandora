package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"
)

// 定时运行打卡：开发项目里定时开的运行（巡检兜底、报错分组）每次跑完 patrol.sh 来打一次卡，带上自己该多久来一次；
// 监控应用读它，过了两个周期还没来就报。起因：日程停了、宿主线程被归档、运行开不出来时没有任何一环报错
// （12-13 到 12-19 宿主被归档，日程停了六天）。
//
// 接收端与心跳同一个公开应用，只认 /run/<令牌>，令牌另用一把（WATCH_RUN_TOKEN）：开发项目的 orb 拿到的令牌
// 不能用来冒充生产机心跳。没配这把令牌时整条路 404。
//   POST job=<名字>&every=<分钟>  记下这一次；every=0 表示这个运行撤掉了，删掉它的记录
//   GET                          回 {"<名字>":{"at":"…","every":30},…}

// runBeat 是一个定时运行最近一次打卡：什么时候来的，自己说该每隔几分钟来一次。
type runBeat struct {
	At    time.Time `json:"at"`
	Every int       `json:"every"`
}

const (
	maxRunJobs  = 20
	maxRunEvery = 7 * 24 * 60
	// runGrace 是两个周期之外再等的时间：开机器、连生产、跑脚本要几分钟
	runGrace = 10 * time.Minute
)

var (
	runJob  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,19}$`)
	cadRuns = cadence{5 * time.Minute, 5 * time.Minute}
	// runNames 是告警里给人看的名字；没登记的直接用打卡带的名字
	runNames = map[string]string{"patrol": "巡检兜底", "errors": "报错分组"}
)

// loadRuns 读回上次落盘的打卡。文件坏了（半截、内容是 null）就从空的开始：null 会把 map 解成 nil，往里写会 panic
func (s *hbServer) loadRuns() {
	s.runs = map[string]runBeat{}
	b, err := os.ReadFile(s.runPath)
	if err != nil {
		return
	}
	var runs map[string]runBeat
	if err := json.Unmarshal(b, &runs); err != nil || runs == nil {
		log.Printf("打卡记录读不出来，从空的开始：%v", err)
		return
	}
	s.runs = runs
}

// saveRuns 把当前的打卡落盘，调用方持有 s.mu：两条日程同一分钟触发、同时来打卡时，锁外各写各的快照会让旧的盖掉新的。
// 先写临时文件再改名，进程中途被杀也不留半截文件
func (s *hbServer) saveRuns() {
	b, err := json.Marshal(s.runs)
	if err == nil {
		tmp := s.runPath + ".tmp"
		if err = os.WriteFile(tmp, b, 0o600); err == nil {
			err = os.Rename(tmp, s.runPath)
		}
	}
	if err != nil {
		log.Printf("打卡写盘失败：%v", err)
	}
}

func (s *hbServer) serveRuns(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		b, _ := json.Marshal(s.runs)
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		job := r.PostForm.Get("job")
		every, err := strconv.Atoi(r.PostForm.Get("every"))
		if !runJob.MatchString(job) || err != nil || every < 0 || every > maxRunEvery {
			http.Error(w, "bad check-in", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		if _, known := s.runs[job]; !known && every > 0 && len(s.runs) >= maxRunJobs {
			s.mu.Unlock()
			http.Error(w, "too many jobs", http.StatusBadRequest)
			return
		}
		if every == 0 {
			delete(s.runs, job)
		} else {
			s.runs[job] = runBeat{At: s.now().UTC(), Every: every}
		}
		s.saveRuns()
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// runsCheck 读一次打卡记录，每个运行一项检查：过了两个周期加 runGrace 没打卡算停了。
// 读到了才返回 keep（记录里还在的运行，撤掉的那些由调用方从状态里删）；读不到只回「读不到」那一项。
func (p *prober) runsCheck(ctx context.Context) ([]result, map[string]bool) {
	reader := result{Key: "run", Kind: "run", Name: "定时运行打卡", State: stateOK}
	resp, body, err := p.get(ctx, p.cfg.HeartbeatBase+"/run/"+p.cfg.RunToken, false, 8192)
	if err == nil && resp.StatusCode != http.StatusOK {
		err = fmt.Errorf("回 %d", resp.StatusCode)
	}
	runs := map[string]runBeat{}
	if err == nil {
		err = json.Unmarshal(body, &runs)
	}
	if err != nil {
		// 同心跳：接收端是我们自己的应用，连续 3 次读不到也报（404 多半是两个应用的 WATCH_RUN_TOKEN 不一样）
		reader.State, reader.Message, reader.Need = stateDown, "读不到打卡记录："+errText(err), 3
		return []result{reader}, nil
	}
	rs, keep := []result{reader}, map[string]bool{"run": true}
	now := p.now()
	for job, b := range runs {
		if !runJob.MatchString(job) || b.Every <= 0 || b.At.IsZero() {
			continue
		}
		name := runNames[job]
		if name == "" {
			name = job
		}
		key := "run:" + job
		keep[key] = true
		r := result{Key: key, Kind: "run", Name: "定时运行「" + name + "」", Need: 1}
		age := now.Sub(b.At)
		if age > time.Duration(2*b.Every)*time.Minute+runGrace {
			r.State = stateDown
			r.Message = fmt.Sprintf("%.0f 分钟没打卡（该每 %d 分钟一次）：日程停了、宿主线程被归档，或运行开不出来", age.Minutes(), b.Every)
		} else {
			r.State, r.Message = stateOK, fmt.Sprintf("%.0f 分钟前，每 %d 分钟一次", age.Minutes(), b.Every)
		}
		rs = append(rs, r)
	}
	return rs, keep
}
