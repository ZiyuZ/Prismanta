cmake_minimum_required(VERSION 3.24)
project(prismanta_firmware LANGUAGES C ASM)

set(CMAKE_C_STANDARD 11)
set(CMAKE_C_STANDARD_REQUIRED ON)
set(CMAKE_C_EXTENSIONS OFF)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

option(PRISMANTA_ENABLE_SANITIZERS "Enable ASan/UBSan on host builds" OFF)
option(PRISMANTA_BUILD_SIM_DLL "Build host simulator shared library" ON)

add_library(prismanta_core STATIC
    firmware/core/src/prismanta_core.c
)

target_include_directories(prismanta_core PUBLIC
    ${CMAKE_CURRENT_SOURCE_DIR}/firmware/hal
    ${CMAKE_CURRENT_SOURCE_DIR}/firmware/core/include
)

target_compile_options(prismanta_core PRIVATE
    -Wall -Wextra -Werror -Wshadow -Wconversion
)

if(PRISMANTA_ENABLE_SANITIZERS AND NOT CMAKE_CROSSCOMPILING)
    target_compile_options(prismanta_core PUBLIC -fsanitize=address,undefined -fno-omit-frame-pointer)
    target_link_options(prismanta_core PUBLIC -fsanitize=address,undefined)
endif()

if(PRISMANTA_BUILD_SIM_DLL AND NOT CMAKE_CROSSCOMPILING)
    add_library(prismanta_sim SHARED
        firmware/targets/sim_dll/sim_entry.c
    )
    target_link_libraries(prismanta_sim PRIVATE prismanta_core)
    target_compile_options(prismanta_sim PRIVATE -Wall -Wextra -Werror)
endif()
