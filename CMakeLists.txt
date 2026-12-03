cmake_minimum_required(VERSION 3.16)
project(LR5Gradebook LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

if(MSVC)
    add_compile_options(/utf-8 /W4)
else()
    add_compile_options(-Wall -Wextra -Wpedantic)
endif()

add_executable(gradebook gradebook.cpp)
add_executable(export_grades export_grades.cpp)
