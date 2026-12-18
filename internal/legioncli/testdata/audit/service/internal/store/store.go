package store

import "strconv"

func Save(value int) string {
	return "saved " + strconv.Itoa(value)
}
