package gradebook

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
)

const help = `Команды
  login ID                             сменить пользователя
  list                                 показать доступные предметы, задания и ID
  add-user teacher|student "ФИО"       добавить пользователя
  add-subject "Название"               создать предмет
  assign ПРЕДМЕТ ПОЛЬЗОВАТЕЛЬ          назначить на предмет
  add-report ПРЕДМЕТ "Название"        создать доклад
  add-lab ПРЕДМЕТ "Название"           создать лабораторную
  book ПРЕДМЕТ ДОКЛАД                   записаться
  cancel ПРЕДМЕТ ДОКЛАД                 отменить запись
  approve ПРЕДМЕТ ДОКЛАД СТУДЕНТ       утвердить запись
  submit ПРЕДМЕТ ЗАДАНИЕ                сдать работу
  review ПРЕДМЕТ ЗАДАНИЕ СТУДЕНТ ИТОГ  pass/fail для доклада, 1–10/reject для лабораторной
  requests ПРЕДМЕТ                     показать заявки и отправленные работы
  grades ПРЕДМЕТ                       показать журнал предмета
  my                                    показать свои оценки
  help                                  показать команды
  exit                                  выйти
`

// RunJournal runs the gradebook command with its input, output and diagnostics.
func RunJournal(args []string, in io.Reader, out, diagnostics io.Writer) error {
	if len(args) > 1 {
		return errors.New("Использование: gradebook [путь_к_журналу]")
	}
	file := "journal.txt"
	if len(args) == 1 {
		file = args[0]
	}
	path, err := canonicalFile(file)
	if err != nil {
		return err
	}
	lock, err := lockJournal(path)
	if err != nil {
		return err
	}
	defer os.Remove(lock)

	j := newJournal()
	s := store{file: path}
	if err := s.load(j, false); err != nil {
		return err
	}
	actor := 1
	reader := bufio.NewReader(in)
	fmt.Fprintln(out, "Система учёта оценок. help — команды. Начальная роль: admin (1).")
	for {
		fmt.Fprintf(out, "[%s %d] > ", j.users[actor].role(), actor)
		line, err := readLine(reader)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("Ошибка чтения команды: %w", err)
		}
		args, err := parse(line)
		if err != nil {
			fmt.Fprintln(diagnostics, "Ошибка:", err)
			continue
		}
		if len(args) == 0 {
			continue
		}

		result, quit, err := j.execute(&actor, args, out)
		if err != nil {
			fmt.Fprintln(diagnostics, "Ошибка:", err)
			continue
		}
		if quit {
			return nil
		}
		if result != "" {
			if err := s.save(lock, actor, args); err != nil {
				return err
			}
			fmt.Fprintln(out, result)
		}
	}
}

// execute returns a nonempty message only for changes that must be saved.
func (j *journal) execute(actor *int, args []string, out io.Writer) (message string, quit bool, err error) {
	switch args[0] {
	case "exit", "help", "list", "my":
		if len(args) != 1 {
			return "", false, errors.New("Команда не принимает аргументы")
		}
		switch args[0] {
		case "exit":
			return "", true, nil
		case "help":
			fmt.Fprint(out, help)
		case "list":
			j.list(*actor, out)
		case "my":
			return "", false, j.myGrades(*actor, out)
		}
	case "login", "grades", "requests":
		if len(args) != 2 {
			return "", false, errors.New("Укажите ID")
		}
		id, err := number(args[1])
		if err != nil {
			return "", false, err
		}
		switch args[0] {
		case "login":
			if _, err := j.user(id); err != nil {
				return "", false, err
			}
			*actor = id
		case "grades":
			rows, err := j.subjectRows(*actor, id, false)
			if err != nil {
				return "", false, err
			}
			return "", false, writeReport(textWriter{}, out, rows)
		case "requests":
			return "", false, j.requests(*actor, id, out)
		}
	default:
		message, err := j.change(*actor, args)
		return message, false, err
	}
	return "", false, nil
}

// RunExport writes the final marks for one subject to a new CSV file.
func RunExport(args []string, out io.Writer) error {
	if len(args) != 4 {
		return errors.New("Использование: export_grades ЖУРНАЛ ID_ПОЛЬЗОВАТЕЛЯ ID_ПРЕДМЕТА ФАЙЛ.csv")
	}
	j := newJournal()
	s := store{file: args[0]}
	if err := s.load(j, true); err != nil {
		return err
	}
	actor, err := number(args[1])
	if err != nil {
		return err
	}
	id, err := number(args[2])
	if err != nil {
		return err
	}
	rows, err := j.subjectRows(actor, id, true)
	if err != nil {
		return err
	}
	path := args[3]
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0666)
	if errors.Is(err, os.ErrExist) {
		return errors.New("Выберите новое имя выходного файла")
	}
	if err != nil {
		return fmt.Errorf("Не удалось создать CSV: %w", err)
	}
	err = writeReport(csvWriter{}, file, rows)
	closeErr := file.Close()
	if err = errors.Join(err, closeErr); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("Ошибка записи CSV: %w", err)
	}
	fmt.Fprintf(out, "CSV сохранён. Строк: %d\n", len(rows))
	return nil
}
