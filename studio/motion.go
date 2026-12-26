package main

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MyGo interpolates these styles at paint time and follows the OS motion
// preference. Keep image grading and slider values out of the animations.
type navigationLine struct{}

var (
	feedback    = ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}
	glide       = ui.Animation{Duration: 190 * time.Millisecond, Ease: ui.CubicBezier(.2, 0, 0, 1)}
	colorChange = ui.Animate(&ui.Transition{Animation: feedback, Colors: true})
	navGlide    = ui.Animate(&ui.Transition{Animation: glide, Match: navigationLine{}})
	tileLift    = s.Of(
		s.GroupHover(s.Y(-3), s.Scale(1.025)),
		s.GroupPressed(s.Y(0), s.Scale(.97)),
		ui.Animate(&ui.Transition{Animation: feedback, Pose: true}),
	)
	reveal = s.Of(s.Enter(s.Opacity(0), s.Y(3)), ui.Animate(&ui.Transition{Animation: feedback, Opacity: true, Pose: true}))
)

func pageEnter(from, to int) s.Attr {
	if from == to {
		return s.Attr{}
	}
	dx := 14
	if to < from {
		dx = -dx
	}
	return s.Of(s.Enter(s.X(dx), s.Opacity(.6)), ui.Animate(&ui.Transition{Animation: glide, Pose: true, Opacity: true}))
}

func selectionMotion(r ui.ListRow) s.Attr {
	return s.Of(s.Dynamic(func() s.Attr {
		if r.Selected() {
			return s.Scale(1.07)
		}
		return s.Attr{}
	}), ui.Animate(&ui.Transition{Animation: feedback, Pose: true}))
}

// Move only the wizard contents. The frame, title and step positions stay fixed.
func installEnter(dx int) s.Attr {
	return s.Of(s.Enter(s.X(dx), s.Opacity(.45)), ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 145 * time.Millisecond, Ease: ui.CubicBezier(.15, .8, .25, 1)},
		Pose:      true, Opacity: true,
	}))
}
