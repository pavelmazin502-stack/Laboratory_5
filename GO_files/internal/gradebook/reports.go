package gradebook

import (
	"fmt"
	"io"
	"strings"
)

type row struct {
	subject string
	student string
	task    string
	result  string
}

// The two output formats use the same report rows and different strategies.
type reportWriter interface {
	write(io.Writer, []row) error
}

type textWriter struct{}

func (textWriter) write(out io.Writer, rows []row) error {
	if len(rows) == 0 {
		_, err := fmt.Fprintln(out, "Нет записей")
		return err
	}
	for _, row := range rows {
		if _, err := fmt.Fprintf(out, "%s | %s | %s | %s\n",
			row.subject, row.student, row.task, row.result); err != nil {
			return err
		}
	}
	return nil
}

type csvWriter struct{}

func csvCell(value string) string {
	first := strings.TrimLeft(value, " \t\r\n")
	if value != "" && strings.ContainsRune("\t\r\n", rune(value[0])) ||
		first != "" && strings.ContainsRune("=+-@", rune(first[0])) {
		value = "'" + value
	}
	return "\"" + strings.ReplaceAll(value, "\"", "\"\"") + "\""
}

func (csvWriter) write(out io.Writer, rows []row) error {
	if _, err := io.WriteString(out, "\uFEFFПредмет;Студент;Задание;Результат\r\n"); err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := fmt.Fprintf(out, "%s;%s;%s;%s\r\n",
			csvCell(row.subject), csvCell(row.student), csvCell(row.task), csvCell(row.result)); err != nil {
			return err
		}
	}
	return nil
}

func writeReport(writer reportWriter, out io.Writer, rows []row) error {
	return writer.write(out, rows)
}

func appendRows(rows []row, course *subject, account user, studentID int, finalOnly bool) []row {
	if len(course.tasks) == 0 {
		return append(rows, row{course.title, account.name(), "—", "—"})
	}
	for _, taskID := range sortedIDs(course.tasks) {
		assignment := course.tasks[taskID]
		entry := assignment.submissions[studentID]
		if finalOnly && entry.state != passed && entry.state != failed {
			entry = submission{}
		}
		rows = append(rows, row{
			course.title, account.name(), assignment.kind() + ": " + assignment.title, entry.status(),
		})
	}
	return rows
}

func (j *journal) subjectRows(actor, id int, finalOnly bool) ([]row, error) {
	account, err := j.user(actor)
	if err != nil {
		return nil, err
	}
	course, err := j.subject(id)
	if err != nil {
		return nil, err
	}
	if err := checkTeacher(account, actor, course); err != nil {
		return nil, err
	}

	var rows []row
	for _, student := range sortedIDs(course.students) {
		rows = appendRows(rows, course, j.users[student], student, finalOnly)
	}
	return rows, nil
}

func (j *journal) myGrades(actor int, out io.Writer) error {
	account, err := j.user(actor)
	if err != nil {
		return err
	}
	if err := checkPermission(account, submitAction); err != nil {
		return err
	}
	var rows []row
	for _, id := range sortedIDs(j.subjects) {
		course := j.subjects[id]
		if course.students[actor] {
			rows = appendRows(rows, course, account, actor, false)
		}
	}
	return writeReport(textWriter{}, out, rows)
}

func (j *journal) requests(actor, id int, out io.Writer) error {
	account, err := j.user(actor)
	if err != nil {
		return err
	}
	if err := checkPermission(account, reviewAction); err != nil {
		return err
	}
	course, err := j.subject(id)
	if err != nil {
		return err
	}
	if err := checkTeacher(account, actor, course); err != nil {
		return err
	}

	found := false
	for _, taskID := range sortedIDs(course.tasks) {
		assignment := course.tasks[taskID]
		for _, student := range sortedIDs(assignment.submissions) {
			entry := assignment.submissions[student]
			if entry.state != reserved && entry.state != pending {
				continue
			}
			found = true
			fmt.Fprintf(out, "Задание %d | %s | студент %d | %s | %s\n",
				taskID, assignment.title, student, j.users[student].name(), entry.status())
		}
	}
	if !found {
		fmt.Fprintln(out, "Нет заявок на проверку")
	}
	return nil
}

func (j *journal) list(actor int, out io.Writer) {
	role := j.users[actor].role()
	if role != "student" {
		for _, id := range sortedIDs(j.users) {
			account := j.users[id]
			fmt.Fprintf(out, "Пользователь %d | %s | %s\n", id, account.role(), account.name())
		}
	}
	for _, id := range sortedIDs(j.subjects) {
		course := j.subjects[id]
		if role != "admin" && !course.students[actor] && !course.teachers[actor] {
			continue
		}
		fmt.Fprintf(out, "Предмет %d | %s\n", id, course.title)
		for _, taskID := range sortedIDs(course.tasks) {
			assignment := course.tasks[taskID]
			fmt.Fprintf(out, "  %d | %s | %s", taskID, assignment.kind(), assignment.title)
			if assignment.report {
				if len(assignment.submissions) == 0 {
					fmt.Fprint(out, " | свободен")
				} else {
					fmt.Fprint(out, " | занят")
				}
			}
			fmt.Fprintln(out)
		}
	}
}
