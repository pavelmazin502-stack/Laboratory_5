#include "hpp_files/storage.hpp"

#include <iostream>

int main(int argc, char** argv) {
    try {
        require(argc == 5,
                "Использование: export_grades ЖУРНАЛ ID_ПОЛЬЗОВАТЕЛЯ ID_ПРЕДМЕТА ФАЙЛ.csv");

        Journal journal;
        FileStore store(argv[1]);
        store.load(journal, true);

        const auto rows = journal.subject_rows(number(argv[2]), number(argv[3]), true);
        require(!std::filesystem::exists(std::filesystem::symlink_status(argv[4])),
                "Выберите новое имя выходного файла");

        std::ofstream output(argv[4], std::ios::binary);
        require(bool(output), "Не удалось создать CSV");

        write_report(CsvWriter{}, output, rows);
        output.close();
        require(bool(output), "Ошибка записи CSV");

        std::cout << "CSV сохранён. Строк: " << rows.size() << '\n';
        return 0;
    } catch (const std::exception& error) {
        std::cerr << "Ошибка: " << error.what() << '\n';
        return 1;
    }
}