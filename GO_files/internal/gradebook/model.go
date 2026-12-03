package gradebook

import (
	"slices"
	"strconv"
)

type action uint8

const (
	accountAction action = iota
	subjectAction
	assignAction
	taskAction
	reviewAction
	submitAction
)

// The role types share a name through embedding and implement the user interface.
type user interface {
	name() string
	role() string
	allows(action) bool
}

type person struct{ fullName string }

func (p person) name() string { return p.fullName }

type admin struct{ person }
type teacher struct{ person }
type student struct{ person }

func (admin) role() string   { return "admin" }
func (teacher) role() string { return "teacher" }
func (student) role() string { return "student" }

func (admin) allows(a action) bool {
	return a == accountAction || a == subjectAction || a == assignAction
}

func (teacher) allows(a action) bool { return a != submitAction }
func (student) allows(a action) bool { return a == submitAction }

type state uint8

const (
	empty state = iota
	reserved
	approved
	pending
	passed
	failed
	rejected
)

type submission struct {
	state state
	grade int
}

func (s submission) status() string {
	switch s.state {
	case reserved:
		return "запись на утверждении"
	case approved:
		return "запись утверждена"
	case pending:
		return "ожидает проверки"
	case passed:
		if s.grade != 0 {
			return strconv.Itoa(s.grade)
		}
		return "сдано"
	case failed:
		return "не сдано"
	case rejected:
		return "отвергнуто"
	default:
		return "—"
	}
}

type task struct {
	report      bool
	title       string
	submissions map[int]submission
}

func (t *task) kind() string {
	if t.report {
		return "Доклад"
	}
	return "Лабораторная"
}

type subject struct {
	title    string
	teachers map[int]bool
	students map[int]bool
	tasks    map[int]*task
}

type journal struct {
	users       map[int]user
	subjects    map[int]*subject
	nextUser    int
	nextSubject int
	nextTask    int
}

func newJournal() *journal {
	return &journal{
		users:       map[int]user{1: admin{person{"Суперпользователь"}}},
		subjects:    make(map[int]*subject),
		nextUser:    2,
		nextSubject: 1,
		nextTask:    1,
	}
}

func sortedIDs[T any](items map[int]T) []int {
	ids := make([]int, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
