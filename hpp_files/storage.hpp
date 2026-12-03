#pragma once

#include "journal.hpp"

#include <filesystem>
#include <fstream>

class JournalWriteLock {
    std::filesystem::path directory;

public:
    explicit JournalWriteLock(const std::filesystem::path& file) : directory(file) {
        directory += ".lock";
        require(std::filesystem::create_directory(directory),
                "Журнал уже открыт на запись. Каталог блокировки: " + directory.string());
    }

    JournalWriteLock(const JournalWriteLock&) = delete;
    JournalWriteLock& operator=(const JournalWriteLock&) = delete;

    std::filesystem::path temporary_file() const {
        return directory / "journal.tmp";
    }

    ~JournalWriteLock() {
        std::error_code error;
        std::filesystem::remove(temporary_file(), error);
        std::filesystem::remove(directory, error);
    }
};

class FileStore {
    std::filesystem::path file;
    std::vector<std::string> history;

public:
    explicit FileStore(std::filesystem::path path) : file(std::move(path)) {}

    void load(Journal& journal, bool required) {
        if (!std::filesystem::exists(file)) {
            require(!required, "Файл журнала не найден");
            return;
        }

        require(std::filesystem::is_regular_file(file), "Журнал должен быть обычным файлом");
        std::ifstream input(file);
        require(bool(input), "Не удалось открыть журнал");

        std::string line;
        while (std::getline(input, line)) {
            try {
                auto args = parse(line);
                require(args.size() >= 2, "Ожидаются ID пользователя и команда");
                const int actor = number(args.front());
                args.erase(args.begin());
                journal.change(actor, args);
            } catch (const std::runtime_error& error) {
                throw std::runtime_error(
                    "Журнал, строка " + std::to_string(history.size() + 1)
                    + ": " + error.what()
                );
            }
            history.push_back(line);
        }

        require(input.eof() && !input.bad(), "Ошибка чтения журнала");
    }

    void save(const JournalWriteLock& lock, int actor,
              const std::vector<std::string>& args) {
        std::ostringstream entry;
        entry << actor;

        for (const auto& arg : args) {
            entry << ' ' << std::quoted(arg);
        }

        const auto temporary = lock.temporary_file();
        std::ofstream output(temporary, std::ios::trunc);
        require(bool(output), "Не удалось открыть временный файл");

        for (const auto& line : history) {
            output << line << '\n';
        }
        output << entry.str() << '\n';
        output.close();
        require(bool(output), "Ошибка записи журнала");

        std::filesystem::rename(temporary, file);
        history.push_back(entry.str());
    }
};