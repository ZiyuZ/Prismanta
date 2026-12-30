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
add_compile_options("$<$<COMPILE_LANGUAGE:C>:-Wall;-Wextra;-Werror;-Wshadow;-Wconversion>")

option(PRISMANTA_ENABLE_SANITIZERS "Enable ASan/UBSan on host builds" OFF)
option(PRISMANTA_BUILD_SIM_DLL "Build host simulator shared library" ON)

add_library(prismanta_core STATIC
    firmware/core/src/prismanta_core.c
)

target_include_directories(prismanta_core PUBLIC
    ${CMAKE_CURRENT_SOURCE_DIR}/firmware/hal
    ${CMAKE_CURRENT_SOURCE_DIR}/firmware/core/include
)

set(version_file "${CMAKE_CURRENT_SOURCE_DIR}/studio/release/VERSION")
set_property(DIRECTORY APPEND PROPERTY CMAKE_CONFIGURE_DEPENDS "${version_file}")
file(READ "${version_file}" prismanta_version)
string(STRIP "${prismanta_version}" prismanta_version)
if(NOT prismanta_version MATCHES "^[0-9]+[.][0-9]+[.][0-9]+$")
    message(FATAL_ERROR "Invalid Prismanta version: ${prismanta_version}")
endif()
target_compile_definitions(prismanta_core PUBLIC PRISMANTA_FIRMWARE_VERSION="${prismanta_version}")

# The simulator and camera share the same source ID, including uncommitted
# edits. Reconfigure on edits as well as additions, even for cmake --build.
option(PRISMANTA_DEVELOPMENT "Mark local firmware with its source ID" ON)
if(PRISMANTA_DEVELOPMENT)
    file(GLOB_RECURSE firmware_inputs CONFIGURE_DEPENDS RELATIVE "${CMAKE_CURRENT_SOURCE_DIR}"
        firmware/core/*.c firmware/core/*.h firmware/core/*.inc firmware/hal/*.h
        firmware/targets/g100d/*.c firmware/targets/g100d/*.h firmware/targets/g100d/*.inc
        firmware/targets/g100d/*.S firmware/targets/g100d/*.ld)
    list(APPEND firmware_inputs CMakeLists.txt CMakePresets.json studio/cmd/fwfooter/main.go studio/release/VERSION)
    set(source_hashes "")
    foreach(input IN LISTS firmware_inputs)
        set_property(DIRECTORY APPEND PROPERTY CMAKE_CONFIGURE_DEPENDS "${CMAKE_CURRENT_SOURCE_DIR}/${input}")
        file(READ "${CMAKE_CURRENT_SOURCE_DIR}/${input}" content)
        string(SHA256 digest "${content}")
        string(APPEND source_hashes "${input}:${digest}\n")
    endforeach()
    string(SHA256 digest "${source_hashes}")
    string(SUBSTRING "${digest}" 0 8 build_id)
    message(STATUS "Prismanta development build: ${build_id}")
    target_compile_definitions(prismanta_core PUBLIC PRISMANTA_BUILD_ID="${build_id}")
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
endif()

if(PRISMANTA_ENABLE_SANITIZERS AND NOT CMAKE_CROSSCOMPILING)
    target_compile_options(prismanta_core PUBLIC -fsanitize=address,undefined -fno-omit-frame-pointer)
    target_link_options(prismanta_core PUBLIC -fsanitize=address,undefined)
    enable_testing()
    function(prismanta_test suite library)
        add_executable(${suite}_test firmware/tests/${suite}.c)
        target_link_libraries(${suite}_test PRIVATE ${library})
        add_test(NAME ${suite} COMMAND ${suite}_test
            "${CMAKE_CURRENT_SOURCE_DIR}/studio/assets/builtin_films.nlut")
    endfunction()
    prismanta_test(film_shelf prismanta_core)
    prismanta_test(g100d_ui prismanta_g100d)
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
    find_program(PRISMANTA_GO_EXE go REQUIRED)
    add_custom_command(TARGET prismanta_g100d_elf POST_BUILD
        BYPRODUCTS "${CMAKE_CURRENT_BINARY_DIR}/G100DLDR.BIN"
        COMMAND ${PRISMANTA_OBJCOPY} -O binary
            "$<TARGET_FILE:prismanta_g100d_elf>"
            "${CMAKE_CURRENT_BINARY_DIR}/G100DLDR.BIN"
        COMMAND ${PRISMANTA_GO_EXE} run "${CMAKE_CURRENT_SOURCE_DIR}/studio/cmd/fwfooter"
            "${CMAKE_CURRENT_BINARY_DIR}/G100DLDR.BIN"
        WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
        COMMENT "Generating G100DLDR.BIN with PMFT CRC-32 footer"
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
    set_target_properties(prismanta_sim PROPERTIES PREFIX "")
endif()
