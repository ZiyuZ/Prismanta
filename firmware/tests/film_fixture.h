#ifndef PRISMANTA_TEST_FILM_FIXTURE_H
#define PRISMANTA_TEST_FILM_FIXTURE_H

#include "prismanta_core.h"
#include <stdio.h>

/* The first 24 stocks have distinct film icons. Later records include
 * alternate scans, which deliberately share their stock's icon. */
#define TEST_FILMS 24u
static uint8_t pack[PRISMANTA_NLUT_HEADER_LEN + TEST_FILMS * PRISMANTA_NLUT_REC_SIZE];

static bool load_test_films(const char *path) {
    FILE *file = fopen(path, "rb");
    if (file == NULL) return false;
    size_t n = fread(pack, 1u, sizeof(pack), file);
    if (fclose(file) != 0 || n != sizeof(pack)) return false;
    pack[4] = TEST_FILMS;
    pack[5] = 0u;
    return true;
}

#endif
