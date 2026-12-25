package handler

import (
	"fmt"
	"time"
	// The image has no guaranteed zone files; without them Go falls back to UTC.
	_ "time/tzdata"
)

// learningZone is the zone whose calendar day the learner lives in.
var learningZone = mustLoadZone("Asia/Shanghai")

func mustLoadZone(name string) *time.Location {
	zone, err := time.LoadLocation(name)
	if err != nil {
		panic(fmt.Sprintf("load time zone %s: %v", name, err))
	}
	return zone
}

// learningTime expresses t in the learning zone, whatever zone t came in.
func learningTime(t time.Time) time.Time { return t.In(learningZone) }
