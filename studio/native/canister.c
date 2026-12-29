#include "../../third_party/nova/canister.c"

/* Keep this count in sync with the film catalog. Cgo does not track changes
 * to the stock definitions outside this package when reusing cached builds. */
_Static_assert(sizeof(filmdb) / sizeof(filmdb[0]) == 101, "check built-in canister labels");
