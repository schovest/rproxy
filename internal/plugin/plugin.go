package plugin

import "net"

type Plugin interface {
	Name() string
	OnConnect(local, remote net.Addr) error
	OnData(direction string, data []byte) ([]byte, error)
	OnClose(local, remote net.Addr, err error)
}

type Chain struct {
	plugins []Plugin
}

func NewChain(plugins ...Plugin) *Chain {
	return &Chain{plugins: plugins}
}

func (c *Chain) Add(p Plugin) {
	c.plugins = append(c.plugins, p)
}

func (c *Chain) OnConnect(local, remote net.Addr) error {
	for _, p := range c.plugins {
		if err := p.OnConnect(local, remote); err != nil {
			return err
		}
	}
	return nil
}

func (c *Chain) OnData(direction string, data []byte) ([]byte, error) {
	var err error
	for _, p := range c.plugins {
		data, err = p.OnData(direction, data)
		if err != nil {
			return nil, err
		}
	}
	return data, nil
}

func (c *Chain) OnClose(local, remote net.Addr, err error) {
	for _, p := range c.plugins {
		p.OnClose(local, remote, err)
	}
}
