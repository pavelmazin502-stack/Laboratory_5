package gradebook

import (
	"errors"
	"fmt"
	"strings"
)

func (j *journal) user(id int) (user, error) {
	account, found := j.users[id]
	if !found {
		return nil, errors.New("Пользователь не найден")
	}
	return account, nil
}

func (j *journal) subject(id int) (*subject, error) {
	course, found := j.subjects[id]
	if !found {
		return nil, errors.New("Предмет не найден")
	}
	return course, nil
}

func checkPermission(account user, permission action) error {
	if !account.allows(permission) {
		return errors.New("Недостаточно прав")
	}
	return nil
}

func checkTeacher(account user, actor int, course *subject) error {
	if account.role() != "admin" && !course.teachers[actor] {
		return errors.New("Вы не назначены преподавателем этого предмета")
	}
	return nil
}

func expectArgs(args []string, expected int) error {
	if len(args) != expected {
		return errors.New("Неверное число аргументов. Введите help")
	}
	return nil
}

func checkName(value string) error {
	if strings.Trim(value, " \t\r") == "" {
		return errors.New("Введите непустое имя")
	}
	return nil
}

func (j *journal) addUser(role, name string) (string, error) {
	var account user
	switch role {
	case "teacher":
		account = teacher{person{name}}
	case "student":
		account = student{person{name}}
	default:
		return "", errors.New("Доступны роли teacher и student")
	}
	if err := checkName(name); err != nil {
		return "", err
	}

	id := j.nextUser
	j.users[id] = account
	j.nextUser++
	return fmt.Sprintf("Пользователь %d", id), nil
}

func (j *journal) addSubject(account user, actor int, name string) (string, error) {
	if err := checkName(name); err != nil {
		return "", err
	}
	course := &subject{
		title:    name,
		teachers: make(map[int]bool),
		students: make(map[int]bool),
		tasks:    make(map[int]*task),
	}
	if account.role() == "teacher" {
		course.teachers[actor] = true
	}

	id := j.nextSubject
	j.subjects[id] = course
	j.nextSubject++
	return fmt.Sprintf("Предмет %d", id), nil
}

func (j *journal) assign(course *subject, value string) (string, error) {
	id, err := number(value)
	if err != nil {
		return "", err
	}
	account, err := j.user(id)
	if err != nil {
		return "", err
	}

	var members map[int]bool
	switch account.role() {
	case "teacher":
		members = course.teachers
	case "student":
		members = course.students
	default:
		return "", errors.New("Назначить можно студента или преподавателя")
	}
	if members[id] {
		return "", errors.New("Пользователь уже назначен")
	}
	members[id] = true
	return "Пользователь назначен", nil
}

func (j *journal) addTask(course *subject, title string, report bool) (string, error) {
	if err := checkName(title); err != nil {
		return "", err
	}
	id := j.nextTask
	course.tasks[id] = &task{title: title, report: report, submissions: make(map[int]submission)}
	j.nextTask++
	return fmt.Sprintf("Задание %d", id), nil
}

func (t *task) studentAction(actor int, command string) (string, error) {
	current := t.submissions[actor].state
	switch command {
	case "book":
		if !t.report || len(t.submissions) != 0 {
			return "", errors.New("Доклад недоступен для записи")
		}
		t.submissions[actor] = submission{state: reserved}
		return "Запись ожидает утверждения", nil
	case "cancel":
		if !t.report || current != reserved {
			return "", errors.New("Отменить можно только неутверждённую запись")
		}
		delete(t.submissions, actor)
		return "Доклад снова свободен", nil
	case "submit":
		allowed := t.report && current == approved ||
			!t.report && (current == empty || current == rejected)
		if !allowed {
			return "", errors.New("Сейчас отправка недоступна")
		}
		t.submissions[actor] = submission{state: pending}
		return "Отправлено на проверку", nil
	default:
		return "", errors.New("Неизвестная команда")
	}
}

func (t *task) teacherAction(command string, args []string) (string, error) {
	studentID, err := number(args[3])
	if err != nil {
		return "", err
	}
	entry, found := t.submissions[studentID]
	if !found {
		return "", errors.New("Запись или сдача не найдена")
	}
	if command == "approve" {
		if !t.report || entry.state != reserved {
			return "", errors.New("Нет заявки на утверждение")
		}
		t.submissions[studentID] = submission{state: approved}
		return "Запись утверждена", nil
	}

	if entry.state != pending {
		return "", errors.New("Работа не ожидает проверки")
	}
	entry, err = t.result(args[4])
	if err != nil {
		return "", err
	}
	t.submissions[studentID] = entry
	return "Сохранено: " + entry.status(), nil
}

func (t *task) result(value string) (submission, error) {
	if t.report {
		switch value {
		case "pass":
			return submission{state: passed}, nil
		case "fail":
			return submission{state: failed}, nil
		default:
			return submission{}, errors.New("Для доклада: pass или fail")
		}
	}
	if value == "reject" {
		return submission{state: rejected}, nil
	}
	grade, err := number(value)
	if err != nil {
		return submission{}, err
	}
	if grade > 10 {
		return submission{}, errors.New("Оценка должна быть от 1 до 10")
	}
	return submission{state: passed, grade: grade}, nil
}

type commandSpec struct {
	arity      int
	permission action
}

var mutations = map[string]commandSpec{
	"add-user":    {3, accountAction},
	"add-subject": {2, subjectAction},
	"assign":      {3, assignAction},
	"add-report":  {3, taskAction},
	"add-lab":     {3, taskAction},
	"book":        {3, submitAction},
	"cancel":      {3, submitAction},
	"submit":      {3, submitAction},
	"approve":     {4, reviewAction},
	"review":      {5, reviewAction},
}

func (j *journal) change(actor int, args []string) (string, error) {
	if len(args) == 0 {
		return "", errors.New("Пустая команда")
	}
	command := args[0]
	spec, exists := mutations[command]
	if !exists {
		return "", errors.New("Неизвестная команда. Введите help")
	}
	if err := expectArgs(args, spec.arity); err != nil {
		return "", err
	}
	account, err := j.user(actor)
	if err != nil {
		return "", err
	}
	if err := checkPermission(account, spec.permission); err != nil {
		return "", err
	}

	switch command {
	case "add-user":
		return j.addUser(args[1], args[2])
	case "add-subject":
		return j.addSubject(account, actor, args[1])
	}

	id, err := number(args[1])
	if err != nil {
		return "", err
	}
	course, err := j.subject(id)
	if err != nil {
		return "", err
	}
	if spec.permission == submitAction {
		if !course.students[actor] {
			return "", errors.New("Вы не записаны на предмет")
		}
	} else if err := checkTeacher(account, actor, course); err != nil {
		return "", err
	}

	switch command {
	case "assign":
		return j.assign(course, args[2])
	case "add-report", "add-lab":
		return j.addTask(course, args[2], command == "add-report")
	}

	taskID, err := number(args[2])
	if err != nil {
		return "", err
	}
	assignment, found := course.tasks[taskID]
	if !found {
		return "", errors.New("Задание не найдено")
	}
	if spec.permission == submitAction {
		return assignment.studentAction(actor, command)
	}
	return assignment.teacherAction(command, args)
}
