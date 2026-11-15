package main

import (
	"github.com/aegispanel/nodeagent/outbound"
	"github.com/pion/transport/v5"
	"github.com/pion/transport/v5/stdnet"
)

// userNetwork只用于本CLI的用户态模式，不具备TUN绕行或移动端protect能力。
// 嵌入宿主仍须自行实现FrawNetworkProvider，不能在协议层隐式回退裸socket。
type userNetwork struct{ outbound.Dialer }

func (userNetwork) FrawNetwork() (transport.Net, error) { return stdnet.NewNet() }
