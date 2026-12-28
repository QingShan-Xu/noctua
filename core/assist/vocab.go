package assist

import (
	"errors"
	"math"
	"time"
)

type VocabularyCard struct {
	Word, Definition          string
	Repetitions, IntervalDays int
	Ease                      float64
	Due                       time.Time
}

// Review applies one SM-2 grade (0..5) at the reader's local calendar date.
func (c VocabularyCard) Review(grade int, now time.Time) (VocabularyCard, error) {
	if grade < 0 || grade > 5 {
		return c, errors.New("SM-2 grade must be between 0 and 5")
	}
	if c.Ease == 0 {
		c.Ease = 2.5
	}
	if grade < 3 {
		c.Repetitions = 0
		c.IntervalDays = 1
	} else {
		switch c.Repetitions {
		case 0:
			c.IntervalDays = 1
		case 1:
			c.IntervalDays = 6
		default:
			c.IntervalDays = int(math.Ceil(float64(c.IntervalDays) * c.Ease))
		}
		c.Repetitions++
	}
	difference := float64(5 - grade)
	c.Ease = max(1.3, c.Ease+0.1-difference*(0.08+difference*0.02))
	c.Due = now.AddDate(0, 0, c.IntervalDays)
	return c, nil
}
