package main

import (
	"errors"
	"math/rand/v2"
	"strings"
	"sync"

	cp "github.com/curlpro/curlpro"
)

// Only real, installed profile/device combinations can participate. Cache
// names, never a choice: separate BAS clients own independent sessions.
type deviceCatalog struct {
	all, h3 []string
}

var deviceProfiles = sync.OnceValues(func() (deviceCatalog, error) {
	var catalog deviceCatalog
	names, err := profiles()
	if err != nil {
		return catalog, err
	}
	for _, name := range names {
		p, err := cp.GetProfile(name)
		if err != nil {
			return catalog, err
		}
		if !p.HasDevices() {
			continue
		}
		catalog.all = append(catalog.all, name)
		if p.HTTP3.Enabled() {
			catalog.h3 = append(catalog.h3, name)
		}
	}
	return catalog, nil
})

func resolveDevice(c *command) error {
	if strings.EqualFold(c.Profile, "random") {
		catalog, err := deviceProfiles()
		if err != nil {
			return err
		}
		names := catalog.all
		if c.SessionProtocol == cp.ProtoH3 {
			names = catalog.h3
		}
		if len(names) == 0 {
			return errors.New("no built-in device supports this protocol")
		}
		c.Profile = names[rand.IntN(len(names))]
		c.Device, c.Devices = "random", ""
		c.randomProfile = true
	}
	if strings.EqualFold(c.Device, "random") && strings.TrimSpace(c.Devices) == "" {
		if c.preset != nil {
			names := c.preset.DeviceNames()
			if len(names) == 0 {
				return errors.New("the imported profile has no device list")
			}
			c.Device = names[rand.IntN(len(names))]
			return nil
		}
		p, err := cp.GetProfile(c.Profile)
		if err != nil {
			return err
		}
		device, err := p.PickDevice("random")
		if err != nil {
			return err
		}
		c.Device = device.Name
	}
	return nil
}
