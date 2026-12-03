#pragma once

#include "domain.hpp"

#include <charconv>
#include <iomanip>
#include <memory>
#include <sstream>

inline int number(const std::string& input) {
    int value = 0;
    const auto end = input.data() + input.size();
    const auto result = std::from_chars(input.data(), end, value);

    require(result.ec == std::errc{} && result.ptr == end && value > 0,
            "Ожидается положительное целое число: " + input);

    return value;
}

inline std::vector<std::string> parse(const std::string& line) {
    std::istringstream stream(line);
    std::vector<std::string> args;
    std::string item;

    while (stream >> std::ws && stream.peek() != std::char_traits<char>::eof()) {
        require(bool(stream >> std::quoted(item)), "Проверьте кавычки");

        const int next = stream.peek();
        require(next == std::char_traits<char>::eof()
                    || next == ' ' || next == '\t'
                    || next == '\r' || next == '\v' || next == '\f',
                "Разделяйте аргументы пробелами");

        args.push_back(item);
    }

    return args;
}

class Journal {
    std::map<int, std::unique_ptr<User>> users;
    std::map<int, Subject> subjects;
    int next_user = 2;
    int next_subject = 1;
    int next_task = 1;

    void check(int actor, Action action) const {
        require(user(actor).allows(action), "Недостаточно прав");
    }

    static bool member(const Subject& subject, int actor) {
        return subject.teachers.find(actor) != subject.teachers.end()
            || subject.students.find(actor) != subject.students.end();
    }

    const Subject& find_subject(int id) const {
        const auto found = subjects.find(id);
        require(found != subjects.end(), "Предмет не найден");
        return found->second;
    }

    void check_teacher(const Subject& subject, int actor) const {
        require(user(actor).role() == "admin"
                    || subject.teachers.find(actor) != subject.teachers.end(),
                "Вы не назначены преподавателем этого предмета");
    }

    static void append_rows(std::vector<Row>& rows, const Subject& subject,
                            const User& student, int student_id, bool final_only) {
        if (subject.tasks.empty()) {
            rows.push_back({subject.title, student.name, "—", "—"});
        }

        for (const auto& [id, task] : subject.tasks) {
            const auto found = task.submissions.find(student_id);
            Submission entry = found == task.submissions.end()
                ? Submission{} : found->second;

            if (final_only && entry.state != State::passed && entry.state != State::failed) {
                entry = {};
            }

            rows.push_back({
                subject.title,
                student.name,
                (task.report ? "Доклад: " : "Лабораторная: ") + task.title,
                status(entry)
            });
        }
    }

public:
    Journal() {
        users.emplace(1, std::make_unique<Admin>("Суперпользователь"));
    }

    const User& user(int id) const {
        const auto found = users.find(id);
        require(found != users.end(), "Пользователь не найден");
        return *found->second;
    }

    std::vector<Row> subject_rows(int actor, int id, bool final_only = false) const {
        const auto& subject = find_subject(id);
        check_teacher(subject, actor);

        std::vector<Row> rows;
        for (int student : subject.students) {
            append_rows(rows, subject, user(student), student, final_only);
        }
        return rows;
    }

    void requests(int actor, int id, std::ostream& out) const {
        check(actor, Action::review);
        const auto& subject = find_subject(id);
        check_teacher(subject, actor);

        bool found = false;
        for (const auto& [task_id, task] : subject.tasks) {
            for (const auto& [student_id, entry] : task.submissions) {
                if (entry.state != State::reserved && entry.state != State::pending) {
                    continue;
                }

                found = true;
                out << "Задание " << task_id << " | " << task.title
                    << " | студент " << student_id << " | " << user(student_id).name
                    << " | " << status(entry) << '\n';
            }
        }

        if (!found) {
            out << "Нет заявок на проверку\n";
        }
    }

    void list(int actor, std::ostream& out) const {
        const std::string role = user(actor).role();

        if (role != "student") {
            for (const auto& [id, account] : users) {
                out << "Пользователь " << id << " | " << account->role()
                    << " | " << account->name << '\n';
            }
        }

        for (const auto& [id, subject] : subjects) {
            if (role != "admin" && !member(subject, actor)) {
                continue;
            }

            out << "Предмет " << id << " | " << subject.title << '\n';
            for (const auto& [task_id, task] : subject.tasks) {
                out << "  " << task_id << " | "
                    << (task.report ? "Доклад" : "Лабораторная") << " | " << task.title;
                if (task.report) {
                    out << (task.submissions.empty() ? " | свободен" : " | занят");
                }
                out << '\n';
            }
        }
    }

    void my_grades(int actor, std::ostream& out) const {
        check(actor, Action::submit);

        std::vector<Row> rows;
        for (const auto& [id, subject] : subjects) {
            if (subject.students.find(actor) != subject.students.end()) {
                append_rows(rows, subject, user(actor), actor, false);
            }
        }
        write_report(TextWriter{}, out, rows);
    }

    std::string change(int actor, const std::vector<std::string>& args) {
        require(!args.empty(), "Пустая команда");
        const std::string& cmd = args.front();

        const auto size_is = [&](std::size_t size) {
            require(args.size() == size, "Неверное число аргументов. Введите help.");
        };

        const auto title = [&](std::size_t index) -> const std::string& {
            require(args[index].find_first_not_of(" \t\r") != std::string::npos,
                    "Введите непустое имя");
            return args[index];
        };

        if (cmd == "add-user") {
            size_is(3);
            check(actor, Action::account);

            std::unique_ptr<User> account;
            if (args[1] == "teacher") {
                account = std::make_unique<Teacher>(title(2));
            } else if (args[1] == "student") {
                account = std::make_unique<Student>(title(2));
            } else {
                throw std::runtime_error("Доступны роли teacher и student");
            }

            const int id = next_user++;
            users.emplace(id, std::move(account));
            return "Пользователь " + std::to_string(id);
        }

        if (cmd == "add-subject") {
            size_is(2);
            check(actor, Action::subject);

            Subject value{title(1), {}, {}, {}};
            if (user(actor).role() == "teacher") {
                value.teachers.insert(actor);
            }

            const int id = next_subject++;
            subjects.emplace(id, std::move(value));
            return "Предмет " + std::to_string(id);
        }

        require(args.size() >= 2, "Укажите ID предмета. Введите help.");
        const auto found = subjects.find(number(args[1]));
        require(found != subjects.end(), "Предмет не найден");
        auto& subject = found->second;

        if (cmd == "assign") {
            size_is(3);
            check(actor, Action::assign);
            check_teacher(subject, actor);

            const int id = number(args[2]);
            const auto role = user(id).role();
            require(role != "admin", "Назначить можно студента или преподавателя");

            auto& members = role == "teacher" ? subject.teachers : subject.students;
            require(members.insert(id).second, "Пользователь уже назначен");
            return "Пользователь назначен";
        }

        if (cmd == "add-report" || cmd == "add-lab") {
            size_is(3);
            check(actor, Action::task);
            check_teacher(subject, actor);

            const std::string& name = title(2);
            const int id = next_task++;
            subject.tasks.emplace(id, Task{cmd == "add-report", name, {}});
            return "Задание " + std::to_string(id);
        }

        require(args.size() >= 3, "Укажите ID задания");
        const auto task_found = subject.tasks.find(number(args[2]));
        require(task_found != subject.tasks.end(), "Задание не найдено");
        auto& task = task_found->second;
        auto& entries = task.submissions;

        if (cmd == "book" || cmd == "cancel" || cmd == "submit") {
            size_is(3);
            check(actor, Action::submit);
            require(subject.students.find(actor) != subject.students.end(),
                    "Вы не записаны на предмет");

            const auto current = entries.find(actor);
            const State state = current == entries.end() ? State::empty : current->second.state;

            if (cmd == "book") {
                require(task.report && entries.empty(), "Доклад недоступен для записи");
                entries.emplace(actor, Submission{State::reserved, 0});
                return "Запись ожидает утверждения";
            }

            if (cmd == "cancel") {
                require(task.report && state == State::reserved,
                        "Отменить можно только неутверждённую запись");
                entries.erase(current);
                return "Доклад снова свободен";
            }

            require(task.report ? state == State::approved
                                : state == State::empty || state == State::rejected,
                    "Сейчас отправка недоступна");

            entries.insert_or_assign(actor, Submission{State::pending, 0});
            return "Отправлено на проверку";
        }

        require(cmd == "approve" || cmd == "review", "Неизвестная команда");
        size_is(cmd == "approve" ? 4 : 5);
        check(actor, Action::review);
        check_teacher(subject, actor);

        const int student = number(args[3]);
        const auto current = entries.find(student);
        require(current != entries.end(), "Запись или сдача не найдена");
        auto& entry = current->second;

        if (cmd == "approve") {
            require(task.report && entry.state == State::reserved,
                    "Нет заявки на утверждение");
            entry.state = State::approved;
            return "Запись утверждена";
        }

        require(entry.state == State::pending, "Работа не ожидает проверки");

        if (task.report) {
            require(args[4] == "pass" || args[4] == "fail",
                    "Для доклада: pass или fail");
            entry.state = args[4] == "pass" ? State::passed : State::failed;
        } else if (args[4] == "reject") {
            entry.state = State::rejected;
        } else {
            const int grade = number(args[4]);
            require(grade <= 10, "Оценка должна быть от 1 до 10");
            entry = {State::passed, grade};
        }

        return "Сохранено: " + status(entry);
    }
};