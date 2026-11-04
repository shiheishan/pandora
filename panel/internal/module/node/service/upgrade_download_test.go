package service

import (
	"context"
	"testing"
)

func TestPdndDownloadBase(t *testing.T) {
	s := &Service{}
	s.pdnd.origin = "https://panel.example.test"
	if got := s.pdndDownloadBase(context.Background()); got != "https://panel.example.test" {
		t.Fatalf("没装配接入时回落配置的 public_base_url，got %q", got)
	}
	s.UseEnrollment(nil, InstallTarget{BaseURL: "https://panel.example.test"})
	s.enroll.comm = func(context.Context) string { return "https://comm.example.test:8443" }
	if got := s.pdndDownloadBase(context.Background()); got != "https://comm.example.test:8443" {
		t.Fatalf("设了通信域名就用它，got %q", got)
	}
	s.enroll.comm = func(context.Context) string { return "" }
	if got := s.pdndDownloadBase(context.Background()); got != "https://panel.example.test" {
		t.Fatalf("通信域名为空用安装目标，got %q", got)
	}
}
