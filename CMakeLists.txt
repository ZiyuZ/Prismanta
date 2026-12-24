cmake_minimum_required(VERSION 3.24)
project(prismanta_firmware LANGUAGES C ASM)

if(CMAKE_C_COMPILER MATCHES "zig" AND NOT CMAKE_AR)
    find_program(PRISMANTA_ZIG_EXE zig REQUIRED)
    set(CMAKE_C_ARCHIVE_CREATE "\"${PRISMANTA_ZIG_EXE}\" ar qc <TARGET> <LINK_FLAGS> <OBJECTS>")
    set(CMAKE_C_ARCHIVE_FINISH "\"${PRISMANTA_ZIG_EXE}\" ranlib <TARGET>")
endif()

set(CMAKE_C_STANDARD 11)
set(CMAKE_C_STANDARD_REQUIRED ON)
set(CMAKE_C_EXTENSIONS OFF)
set(CMAKE_EXPORT_COMPILE_COMMANDS ON)

option(PRISMANTA_ENABLE_SANITIZERS "Enable ASan/UBSan on host builds" OFF)
option(PRISMANTA_BUILD_SIM_DLL "Build host simulator shared library" ON)

add_library(prismanta_core STATIC
    firmware/core/src/prismanta_core.c
    third_party/nova/canister.c
)
target_include_directories(prismanta_core PRIVATE ${CMAKE_CURRENT_SOURCE_DIR}/third_party/nova)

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
    enable_testing()
    add_executable(film_shelf_test firmware/tests/film_shelf.c)
    target_link_libraries(film_shelf_test PRIVATE prismanta_core)
    target_compile_options(film_shelf_test PRIVATE -Wall -Wextra -Werror -Wshadow -Wconversion)
    add_test(NAME film_shelf COMMAND film_shelf_test
        "${CMAKE_CURRENT_SOURCE_DIR}/crates/prismanta-lut/assets/builtin_films.nlut")
endif()

if(CMAKE_CROSSCOMPILING OR PRISMANTA_ENABLE_SANITIZERS)
    add_library(prismanta_g100d STATIC
        firmware/targets/g100d/g100d_hal.c
        firmware/targets/g100d/g100d_events.c
        firmware/targets/g100d/g100d_font.c
        firmware/targets/g100d/g100d_input.c
        firmware/targets/g100d/g100d_lcd.c
    )
    target_include_directories(prismanta_g100d PUBLIC
        ${CMAKE_CURRENT_SOURCE_DIR}/firmware/targets/g100d
    )
    target_link_libraries(prismanta_g100d PUBLIC prismanta_core)
    target_compile_options(prismanta_g100d PRIVATE
        -Wall -Wextra -Werror -Wshadow -Wconversion
    )

endif()

if(PRISMANTA_ENABLE_SANITIZERS AND NOT CMAKE_CROSSCOMPILING)
    add_executable(g100d_ui_test firmware/tests/g100d_ui.c)
    target_link_libraries(g100d_ui_test PRIVATE prismanta_g100d)
    target_compile_options(g100d_ui_test PRIVATE -Wall -Wextra -Werror -Wshadow -Wconversion)
    add_test(NAME g100d_ui COMMAND g100d_ui_test
        "${CMAKE_CURRENT_SOURCE_DIR}/crates/prismanta-lut/assets/builtin_films.nlut")
endif()

if(CMAKE_CROSSCOMPILING)
    set(PRISMANTA_G100D_LD "${CMAKE_CURRENT_SOURCE_DIR}/firmware/targets/g100d/g100d.ld")

    add_executable(prismanta_g100d_elf
        firmware/targets/g100d/entry.S
        firmware/targets/g100d/g100d_main.c
    )
    set_target_properties(prismanta_g100d_elf PROPERTIES
        OUTPUT_NAME "prismanta_g100d"
        SUFFIX ".elf"
        LINK_DEPENDS "${PRISMANTA_G100D_LD}"
    )
    target_link_libraries(prismanta_g100d_elf PRIVATE
        prismanta_g100d
        prismanta_core
    )
    target_compile_options(prismanta_g100d_elf PRIVATE
        $<$<COMPILE_LANGUAGE:ASM>:-mcpu=cortex-a7 -mthumb>
        $<$<COMPILE_LANGUAGE:C>:-Wall -Wextra -Werror -Wshadow -Wconversion>
    )
    target_link_options(prismanta_g100d_elf PRIVATE
        -mcpu=cortex-a7
        -mthumb
        -T "${PRISMANTA_G100D_LD}"
        -nostdlib
        -Wl,--gc-sections
        # Keep the public display entry even when the caller lives outside this ELF.
        -Wl,--undefined=g100d_draw_osd
        -Wl,-Map,${CMAKE_CURRENT_BINARY_DIR}/prismanta_g100d.map
    )

    find_program(PRISMANTA_OBJCOPY arm-none-eabi-objcopy REQUIRED)
    add_custom_command(TARGET prismanta_g100d_elf POST_BUILD
        BYPRODUCTS "${CMAKE_CURRENT_BINARY_DIR}/G100DLDR.BIN"
        COMMAND ${PRISMANTA_OBJCOPY} -O binary
            "$<TARGET_FILE:prismanta_g100d_elf>"
            "${CMAKE_CURRENT_BINARY_DIR}/G100DLDR.BIN"
        COMMENT "Generating G100DLDR.BIN from prismanta_g100d.elf"
        VERBATIM
    )
endif()

if(PRISMANTA_BUILD_SIM_DLL AND NOT CMAKE_CROSSCOMPILING)
    add_library(prismanta_sim SHARED
        firmware/targets/sim_dll/sim_entry.c
        firmware/targets/g100d/g100d_lcd.c
    )
    target_include_directories(prismanta_sim PRIVATE firmware/targets/g100d)
    target_link_libraries(prismanta_sim PRIVATE prismanta_core)
    target_compile_options(prismanta_sim PRIVATE -Wall -Wextra -Werror)
    set_target_properties(prismanta_sim PROPERTIES PREFIX "")
endif()
