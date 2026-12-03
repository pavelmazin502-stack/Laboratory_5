#include "hpp_files/storage.hpp"

#include <iostream>

void help() {
    std::cout << R"(Команды
  login ID                              сменить пользователя
  list                                  показать доступные предметы, задания и ID
  add-user teacher|student "ФИО"         добавить пользователя
  add-subject "Название"                 создать предмет
  assign ПРЕДМЕТ ПОЛЬЗОВАТЕЛЬ            назначить на предмет
  add-report ПРЕДМЕТ "Название"          создать доклад
  add-lab ПРЕДМЕТ "Название"             создать лабораторную
  book ПРЕДМЕТ ДОКЛАД                    записаться
  cancel ПРЕДМЕТ ДОКЛАД                  отменить запись
  approve ПРЕДМЕТ ДОКЛАД СТУДЕНТ         утвердить запись
  submit ПРЕДМЕТ ЗАДАНИЕ                 сдать работу
  review ПРЕДМЕТ ЗАДАНИЕ СТУДЕНТ ИТОГ    pass/fail для доклада, 1–10/reject для лабораторной
  requests ПРЕДМЕТ                      показать заявки и отправленные работы
  grades ПРЕДМЕТ                        показать журнал предмета
  my                                     показать свои оценки
  help                                   показать команды
  exit                                   выйти
)";
}

int main(int argc, char** argv) {
    try {
        require(argc <= 2, "Использование: gradebook [путь_к_журналу]");

        Journal journal;
        const auto path = std::filesystem::weakly_canonical(
            argc == 2 ? argv[1] : "journal.txt"
        );
        JournalWriteLock lock(path);
        FileStore store(path);
        store.load(journal, false);

        int actor = 1;
        std::cout << "Система учёта оценок. help — команды. Начальная роль: admin (1).\n";
        std::string line;

        while (std::cout << '[' << journal.user(actor).role() << ' ' << actor
                         << "] > " << std::flush,
               std::getline(std::cin, line)) {
            std::string result;
            std::vector<std::string> args;

            try {
                args = parse(line);
                if (args.empty()) {
                    continue;
                }

                const auto& cmd = args.front();
                if (cmd == "exit" || cmd == "help" || cmd == "list" || cmd == "my") {
                    require(args.size() == 1, "Команда не принимает аргументы");
                    if (cmd == "exit") {
                        break;
                    }

                    if (cmd == "help") {
                        help();
                    } else if (cmd == "list") {
                        journal.list(actor, std::cout);
                    } else {
                        journal.my_grades(actor, std::cout);
                    }
                    continue;
                }

                if (cmd == "login" || cmd == "grades" || cmd == "requests") {
                    require(args.size() == 2, "Укажите ID");
                    const int id = number(args[1]);

                    if (cmd == "login") {
                        journal.user(id);
                        actor = id;
                    } else if (cmd == "grades") {
                        write_report(TextWriter{}, std::cout, journal.subject_rows(actor, id));
                    } else {
                        journal.requests(actor, id, std::cout);
                    }
                    continue;
                }

                result = journal.change(actor, args);
            } catch (const std::runtime_error& error) {
                std::cerr << "Ошибка: " << error.what() << '\n';
                continue;
            }

            store.save(lock, actor, args);
            std::cout << result << '\n';
        }

        return 0;
    } catch (const std::exception& error) {
        std::cerr << "Ошибка: " << error.what() << '\n';
        return 1;
    }
}