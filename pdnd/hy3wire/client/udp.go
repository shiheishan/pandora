package hy3client

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/quicvarint"
)

// HY2 的 UDP 消息（一个 QUIC DATAGRAM 一条）：
//
//	会话号 u32 ‖ 包号 u16 ‖ 分片序号 u8 ‖ 分片数 u8 ‖ varint 地址长 ‖ 地址 ‖ 数据
const (
	udpHeaderFixed = 8
	maxAddrLength  = 2048
	// udpQueue 是每个会话收包队列的长度，满了丢（UDP 语义）。
	udpQueue = 256
	// defragSlots 是每个会话同时重组中的分片包上限。
	defragSlots = 8
	// datagramMargin 与服务端 nativewire/dgram 的 AckMargin 同值。
	datagramMargin = 64
)

// ErrUDPDisabled 表示服务端没开 UDP。
var ErrUDPDisabled = errors.New("hy3: UDP disabled by server")

// UDPPacket 是收到的一个代理 UDP 包。
type UDPPacket struct {
	Addr string
	Data []byte
}

// UDPSession 是一个代理 UDP 会话（对应服务端一个上游 socket）。
type UDPSession struct {
	client   *Client
	id       uint32
	packetID uint16
	sendMu   sync.Mutex
	recv     chan UDPPacket
	done     chan struct{}
	once     sync.Once
	frags    [defragSlots]fragSlot
	nextSlot int
}

type fragSlot struct {
	used     bool
	packetID uint16
	got      int
	parts    [][]byte
}

// ListenUDP 开一个 UDP 会话。
func (c *Client) ListenUDP() (*UDPSession, error) {
	if !c.udpEnabled {
		return nil, ErrUDPDisabled
	}
	c.recvOnce.Do(func() { go c.receiveLoop() })
	c.udpMu.Lock()
	defer c.udpMu.Unlock()
	s := &UDPSession{client: c, id: c.udpNextID, recv: make(chan UDPPacket, udpQueue), done: make(chan struct{})}
	c.udpNextID++
	c.udpByID[s.id] = s
	return s, nil
}

// WriteTo 把 data 发往 addr（host:port）；超过单个 DATAGRAM 的上限时分片。
func (s *UDPSession) WriteTo(data []byte, addr string) error {
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	s.packetID++
	header := func(fragID, fragCount uint8) []byte {
		b := binary.BigEndian.AppendUint32(nil, s.id)
		b = binary.BigEndian.AppendUint16(b, s.packetID)
		b = append(b, fragID, fragCount)
		b = quicvarint.Append(b, uint64(len(addr)))
		return append(b, addr...)
	}
	whole := append(header(0, 1), data...)
	err := s.client.sendDatagram(whole)
	var tooLarge *quic.DatagramTooLargeError
	if !errors.As(err, &tooLarge) {
		return err
	}
	// 留 datagramMargin：贴着上限的 DATAGRAM 碰上同包要带 ACK 时装不下，quic-go 会丢。
	chunk := int(tooLarge.MaxDatagramPayloadSize) - datagramMargin - len(header(0, 1))
	if chunk <= 0 {
		return err
	}
	count := (len(data) + chunk - 1) / chunk
	if count > 255 {
		return err
	}
	for i := 0; i < count; i++ {
		part := data[i*chunk : min((i+1)*chunk, len(data))]
		if err := s.client.sendDatagram(append(header(uint8(i), uint8(count)), part...)); err != nil {
			return err
		}
	}
	return nil
}

// ReadFrom 等下一个包。
func (s *UDPSession) ReadFrom(ctx context.Context) (UDPPacket, error) {
	select {
	case p := <-s.recv:
		return p, nil
	case <-s.done:
		return UDPPacket{}, net.ErrClosed
	case <-ctx.Done():
		return UDPPacket{}, ctx.Err()
	case <-s.client.conn.Context().Done():
		return UDPPacket{}, io.EOF
	}
}

// Close 关会话（只在本地注销；服务端靠空闲回收）。
func (s *UDPSession) Close() error {
	s.once.Do(func() {
		close(s.done)
		s.client.udpMu.Lock()
		delete(s.client.udpByID, s.id)
		s.client.udpMu.Unlock()
	})
	return nil
}

func (c *Client) sendDatagram(b []byte) error {
	return c.conn.SendDatagram(b)
}

func (c *Client) receiveLoop() {
	for {
		b, err := c.conn.ReceiveDatagram(context.Background())
		if err != nil {
			return
		}
		c.dispatch(b)
	}
}

func (c *Client) dispatch(b []byte) {
	if len(b) < udpHeaderFixed {
		return
	}
	id := binary.BigEndian.Uint32(b[0:4])
	packetID := binary.BigEndian.Uint16(b[4:6])
	fragID, fragCount := b[6], b[7]
	addrLen, n, err := quicvarint.Parse(b[udpHeaderFixed:])
	if err != nil || addrLen > maxAddrLength || uint64(len(b)-udpHeaderFixed-n) < addrLen {
		return
	}
	rest := b[udpHeaderFixed+n:]
	addr, data := string(rest[:addrLen]), rest[addrLen:]
	c.udpMu.Lock()
	s := c.udpByID[id]
	c.udpMu.Unlock()
	if s == nil {
		return
	}
	if fragCount > 1 {
		var ok bool
		if data, ok = s.defrag(packetID, fragID, fragCount, data); !ok {
			return
		}
	} else {
		data = append([]byte(nil), data...)
	}
	select {
	case s.recv <- UDPPacket{Addr: addr, Data: data}:
	default:
	}
}

// defrag 只在收包 goroutine 里调。
func (s *UDPSession) defrag(packetID uint16, fragID, fragCount uint8, data []byte) ([]byte, bool) {
	if fragID >= fragCount {
		return nil, false
	}
	var slot *fragSlot
	for i := range s.frags {
		if s.frags[i].used && s.frags[i].packetID == packetID {
			slot = &s.frags[i]
			break
		}
	}
	if slot == nil || len(slot.parts) != int(fragCount) {
		slot = &s.frags[s.nextSlot]
		s.nextSlot = (s.nextSlot + 1) % defragSlots
		*slot = fragSlot{used: true, packetID: packetID, parts: make([][]byte, fragCount)}
	}
	if slot.parts[fragID] != nil {
		return nil, false
	}
	slot.parts[fragID] = append([]byte(nil), data...)
	slot.got++
	if slot.got != len(slot.parts) {
		return nil, false
	}
	var whole []byte
	for _, part := range slot.parts {
		whole = append(whole, part...)
	}
	*slot = fragSlot{}
	return whole, true
}
