package limits

import "fmt"

type Quota struct{ Capacity, Used int64 }

func (q Quota) Reserve(n int64) error {
	if n <= 0 {
		return fmt.Errorf("units must be positive")
	}
	if q.Used+n > q.Capacity {
		return fmt.Errorf("quota exceeded")
	}
	return nil
}
func (q Quota) Available() int64 {
	if q.Used >= q.Capacity {
		return 0
	}
	return q.Capacity - q.Used
}
