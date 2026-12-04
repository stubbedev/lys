package bar

import (
	"context"
	"log"
)

// tellWallpaperOLED tells the wallpaper, on the loop, which outputs
// lys-wm reports as OLED.
func (s *shellStart) tellWallpaperOLED(names []string) {
	if s.wall == nil {
		return
	}
	s.application.Invoke(func() { s.wall.SetOLEDOutputs(names) })
}

// followPowerSourceForWallpaper tells the wallpaper whether the machine
// runs on its battery, now and at every change UPower publishes, until
// the returned stop. Without a wallpaper to tell, or a machine whose
// power source cannot be read, nothing dims.
func followPowerSourceForWallpaper(battery *onBattery, setOnBattery func(bool), invoke func(func())) (stop func()) {
	if setOnBattery == nil {
		return func() {}
	}
	life, cancel := context.WithCancel(context.Background())
	ticks, stopTicks, err := battery.subscribe(life)
	if err != nil {
		cancel()
		log.Printf("wallpaper: power source: %v; no wallpaper dims for OLED", err)
		return func() {}
	}
	read := func() {
		on, err := battery.read(life)
		if err != nil {
			log.Printf("wallpaper: power source: %v; the OLED dim keeps its last state", err)
			return
		}
		invoke(func() { setOnBattery(on) })
	}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer stopFollowing("wallpaper: power source", stopTicks)
		read()
		for range ticks {
			read()
		}
	}()
	return func() {
		cancel()
		<-finished
	}
}
