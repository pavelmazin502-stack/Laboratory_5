package gradebook

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func runCommands(t *testing.T, path, commands string) (string, string) {
	t.Helper()
	var out, diagnostics bytes.Buffer
	if err := RunJournal([]string{path}, strings.NewReader(commands), &out, &diagnostics); err != nil {
		t.Fatal(err)
	}
	return out.String(), diagnostics.String()
}

func TestDemoAndExport(t *testing.T) {
	demo, err := os.ReadFile("../../demo.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	journalFile := filepath.Join(dir, "journal.txt")
	path := filepath.Join(dir, "results.csv")
	out, errors := runCommands(t, journalFile, string(demo))
	if errors != "" || !strings.Contains(out, "Запись утверждена") ||
		!strings.Contains(out, "Сохранено: отвергнуто") || !strings.Contains(out, "Сохранено: 9") {
		t.Fatalf("demo failed:\n%s\n%s", out, errors)
	}
	out, errors = runCommands(t, journalFile, "login 3\nmy\nexit")
	if errors != "" || !strings.Contains(out, "Полиморфизм | 9") ||
		strings.Contains(out, "Петрова") {
		t.Fatalf("student view after reopen:\n%s\n%s", out, errors)
	}

	var messages bytes.Buffer
	if err := RunExport([]string{journalFile, "3", "1", path}, &messages); err == nil {
		t.Fatal("student was able to export the subject")
	}
	if err := RunExport([]string{journalFile, "2", "1", path}, &messages); err != nil {
		t.Fatal(err)
	}
	csv, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"\uFEFFПредмет;Студент;Задание;Результат",
		"\"Программирование\";\"Иванов Иван Сергеевич\";\"Доклад: Наследование в C++\";\"сдано\"",
		"\"Программирование\";\"Иванов Иван Сергеевич\";\"Лабораторная: Полиморфизм\";\"9\"",
		"\"Программирование\";\"Петрова Анна Игоревна\";\"Доклад: Наследование в C++\";\"—\"",
		"\"Программирование\";\"Петрова Анна Игоревна\";\"Лабораторная: Полиморфизм\";\"—\"",
		"",
	}
	if string(csv) != strings.Join(want, "\r\n") {
		t.Fatalf("unexpected CSV:\n%s", csv)
	}
	if err := RunExport([]string{journalFile, "2", "1", path}, &messages); err == nil {
		t.Fatal("existing CSV was overwritten")
	}
}

func TestCPPJournalCompatibility(t *testing.T) {
	source, err := os.ReadFile("testdata/cpp-journal.txt")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "journal.txt")
	if err := os.WriteFile(path, source, 0600); err != nil {
		t.Fatal(err)
	}
	out, diagnostics := runCommands(t, path, "login 3\nsubmit 1 1\nlogin 2\nreview 1 1 3 pass\nexit")
	if diagnostics != "" || !strings.Contains(out, "Сохранено: сдано") {
		t.Fatalf("C++ journal was not restored:\n%s\n%s", out, diagnostics)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "3 \"submit\" \"1\" \"1\"\n2 \"review\" \"1\" \"1\" \"3\" \"pass\"\n"
	if !bytes.HasPrefix(data, source) || !strings.HasSuffix(string(data), want) {
		t.Fatalf("C++ journal wire format changed:\n%s", data)
	}
}

func TestPermissionsAndTransitions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.txt")
	out, diagnostics := runCommands(t, path, strings.Join([]string{
		"add-user teacher Учитель",
		"add-user student Студент",
		"add-subject Предмет",
		"assign 1 2",
		"assign 1 3",
		"add-report 1 Доклад", // Admin cannot create assignments.
		"login 2",
		"add-lab 1 Работа",
		"add-report 1 Доклад",
		"login 3",
		"book 1 2",
		"submit 1 2", // Must wait for the booking approval.
		"submit 1 1",
		"login 2",
		"approve 1 2 3",
		"review 1 1 3 11",
		"review 1 1 3 10",
		"login 3",
		"cancel 1 2", // Approved bookings cannot be cancelled.
		"submit 1 2",
		"login 2",
		"review 1 2 3 fail",
		"grades 1",
		"exit",
	}, "\n"))
	for _, want := range []string{"Недостаточно прав", "Сейчас отправка недоступна",
		"Оценка должна быть от 1 до 10", "Отменить можно только неутверждённую запись"} {
		if !strings.Contains(diagnostics, want) {
			t.Fatalf("missing validation %q:\n%s", want, diagnostics)
		}
	}
	if !strings.Contains(out, "Лабораторная: Работа | 10") ||
		!strings.Contains(out, "Доклад: Доклад | не сдано") {
		t.Fatalf("wrong final grades:\n%s", out)
	}
}

func TestJournalLockAndQuoting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.txt")
	lock, err := lockJournal(path)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(lock)
	err = RunJournal([]string{path}, strings.NewReader("exit\n"), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "уже открыт на запись") {
		t.Fatalf("second writer did not see lock: %v", err)
	}
	args := []string{"add-subject", "Название с \"кавычками\" и \\ обратной косой"}
	got, err := parse(journalLine(1, args))
	if err != nil || !slices.Equal(got, append([]string{"1"}, args...)) {
		t.Fatalf("quoting did not round-trip: %v, %v", got, err)
	}
	for _, invalid := range []string{"add-subject \"незакрытая", "add-subject \"имя\"без-пробела"} {
		if _, err := parse(invalid); err == nil {
			t.Fatalf("invalid arguments accepted: %q", invalid)
		}
	}
}
