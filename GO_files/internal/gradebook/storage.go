package gradebook

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func number(value string) (int, error) {
	id, err := strconv.ParseInt(value, 10, 32)
	if err != nil || id <= 0 || strings.HasPrefix(value, "+") {
		return 0, fmt.Errorf("Ожидается положительное целое число: %s", value)
	}
	return int(id), nil
}

func space(ch byte) bool {
	return ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '\v' || ch == '\f'
}

// parse uses the same quoting and escape rules as std::quoted in the C++ journal.
func parse(line string) ([]string, error) {
	var args []string
	for i := 0; i < len(line); {
		if space(line[i]) {
			i++
			continue
		}
		if line[i] != '"' {
			begin := i
			for i < len(line) && !space(line[i]) {
				i++
			}
			args = append(args, line[begin:i])
			continue
		}

		i++
		var item strings.Builder
		closed := false
		for i < len(line) {
			ch := line[i]
			i++
			if ch == '"' {
				closed = true
				break
			}
			if ch == '\\' {
				if i == len(line) {
					break
				}
				ch = line[i]
				i++
			}
			item.WriteByte(ch)
		}
		if !closed {
			return nil, errors.New("Проверьте кавычки")
		}
		if i < len(line) && !space(line[i]) {
			return nil, errors.New("Разделяйте аргументы пробелами")
		}
		args = append(args, item.String())
	}
	return args, nil
}

var escapeArg = strings.NewReplacer("\\", "\\\\", "\"", "\\\"")

func journalLine(actor int, args []string) string {
	var line strings.Builder
	line.WriteString(strconv.Itoa(actor))
	for _, arg := range args {
		line.WriteString(" \"")
		line.WriteString(escapeArg.Replace(arg))
		line.WriteByte('"')
	}
	return line.String()
}

func readLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if len(line) > 0 && errors.Is(err, io.EOF) {
		err = nil
	}
	return strings.TrimSuffix(line, "\n"), err
}

type store struct {
	file    string
	history []string
}

func (s *store) load(j *journal, required bool) error {
	info, err := os.Stat(s.file)
	if errors.Is(err, os.ErrNotExist) {
		if !required {
			return nil
		}
		return errors.New("Файл журнала не найден")
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("Журнал должен быть обычным файлом")
	}
	file, err := os.Open(s.file)
	if err != nil {
		return fmt.Errorf("Не удалось открыть журнал: %w", err)
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	for {
		line, err := readLine(reader)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("Ошибка чтения журнала: %w", err)
		}
		if err := replay(j, line); err != nil {
			return fmt.Errorf("Журнал, строка %d: %w", len(s.history)+1, err)
		}
		s.history = append(s.history, line)
	}
}

func replay(j *journal, line string) error {
	args, err := parse(line)
	if err != nil {
		return err
	}
	if len(args) < 2 {
		return errors.New("Ожидаются ID пользователя и команда")
	}
	actor, err := number(args[0])
	if err != nil {
		return err
	}
	_, err = j.change(actor, args[1:])
	return err
}

func canonicalFile(name string) (string, error) {
	path, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if !errors.Is(err, os.ErrNotExist) {
		return resolved, err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, filepath.Base(path)), nil
}

func lockJournal(path string) (string, error) {
	lock := path + ".lock"
	if err := os.Mkdir(lock, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("Журнал уже открыт на запись. Каталог блокировки: %s", lock)
		}
		return "", fmt.Errorf("Не удалось заблокировать журнал: %w", err)
	}
	return lock, nil
}

func (s *store) save(lock string, actor int, args []string) error {
	line := journalLine(actor, args)
	file, err := os.CreateTemp(lock, "journal-*.tmp")
	if err != nil {
		return fmt.Errorf("Не удалось открыть временный файл: %w", err)
	}
	defer os.Remove(file.Name())

	writer := bufio.NewWriter(file)
	for _, previous := range s.history {
		if _, err = writer.WriteString(previous + "\n"); err != nil {
			break
		}
	}
	if err == nil {
		_, err = writer.WriteString(line + "\n")
	}
	if err == nil {
		err = writer.Flush()
	}
	closeErr := file.Close()
	if err = errors.Join(err, closeErr); err != nil {
		return fmt.Errorf("Ошибка записи журнала: %w", err)
	}
	if err := os.Rename(file.Name(), s.file); err != nil {
		return fmt.Errorf("Ошибка замены файла журнала: %w", err)
	}
	s.history = append(s.history, line)
	return nil
}
