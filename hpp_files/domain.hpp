#pragma once

#include <map>
#include <ostream>
#include <set>
#include <stdexcept>
#include <string>
#include <utility>
#include <vector>

inline void require(bool condition, const std::string& message) {
    if (!condition) {
        throw std::runtime_error(message);
    }
}

enum class Action { account, subject, assign, task, review, submit };

class User {
public:
    std::string name;

    explicit User(std::string name) : name(std::move(name)) {}
    virtual ~User() = default;

    virtual bool allows(Action action) const = 0;
    virtual std::string role() const = 0;
};

class Admin final : public User {
public:
    using User::User;

    bool allows(Action action) const override {
        return action == Action::account
            || action == Action::subject
            || action == Action::assign;
    }

    std::string role() const override { return "admin"; }
};

class Teacher final : public User {
public:
    using User::User;

    bool allows(Action action) const override {
        return action != Action::submit;
    }

    std::string role() const override { return "teacher"; }
};

class Student final : public User {
public:
    using User::User;

    bool allows(Action action) const override {
        return action == Action::submit;
    }

    std::string role() const override { return "student"; }
};

enum class State { empty, reserved, approved, pending, passed, failed, rejected };

struct Submission {
    State state = State::empty;
    int grade = 0;
};

inline std::string status(const Submission& submission) {
    switch (submission.state) {
        case State::empty: return "—";
        case State::reserved: return "запись на утверждении";
        case State::approved: return "запись утверждена";
        case State::pending: return "ожидает проверки";
        case State::passed:
            return submission.grade ? std::to_string(submission.grade) : "сдано";
        case State::failed: return "не сдано";
        case State::rejected: return "отвергнуто";
    }

    throw std::logic_error("Неизвестный статус");
}

struct Task {
    bool report;
    std::string title;
    std::map<int, Submission> submissions;
};

struct Subject {
    std::string title;
    std::set<int> teachers;
    std::set<int> students;
    std::map<int, Task> tasks;
};

struct Row {
    std::string subject;
    std::string student;
    std::string task;
    std::string result;
};

class ReportWriter {
public:
    virtual ~ReportWriter() = default;

    virtual void write(
        std::ostream& out,
        const std::vector<Row>& rows
    ) const = 0;
};

class TextWriter final : public ReportWriter {
public:
    void write(std::ostream& out, const std::vector<Row>& rows) const override {
        if (rows.empty()) {
            out << "Нет записей\n";
        }

        for (const auto& row : rows) {
            out << row.subject << " | " << row.student << " | "
                << row.task << " | " << row.result << '\n';
        }
    }
};

class CsvWriter final : public ReportWriter {
    static std::string cell(const std::string& value) {
        std::string out = "\"";
        const auto first = value.find_first_not_of(" \t\r\n");

        if ((!value.empty() && std::string("\t\r\n").find(value.front()) != std::string::npos)
            || (first != std::string::npos
                && std::string("=+-@").find(value[first]) != std::string::npos)) {
            out += '\'';
        }

        for (char ch : value) {
            if (ch == '"') {
                out += '"';
            }
            out += ch;
        }

        return out + '"';
    }

public:
    void write(std::ostream& out, const std::vector<Row>& rows) const override {
        out << "\xEF\xBB\xBFПредмет;Студент;Задание;Результат\r\n";

        for (const auto& row : rows) {
            out << cell(row.subject) << ';' << cell(row.student) << ';'
                << cell(row.task) << ';' << cell(row.result) << "\r\n";
        }
    }
};

inline void write_report(const ReportWriter& writer, std::ostream& out,
                         const std::vector<Row>& rows) {
    writer.write(out, rows);
}