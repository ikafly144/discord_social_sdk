#include <clang-c/Index.h>
#include <stdlib.h>
#include <string.h>

static CXCursor *g_cursors = NULL;
static int g_cursor_count = 0;
static int g_cursor_cap = 0;

static CXType *g_types = NULL;
static int g_type_count = 0;
static int g_type_cap = 0;

static int pushCursor(CXCursor c) {
    if (g_cursor_count >= g_cursor_cap) {
        int newCap = g_cursor_cap == 0 ? 1024 : g_cursor_cap * 2;
        g_cursors = (CXCursor *)realloc(g_cursors, (size_t)newCap * sizeof(CXCursor));
        g_cursor_cap = newCap;
    }
    int id = g_cursor_count++;
    g_cursors[id] = c;
    return id;
}

static int pushType(CXType t) {
    if (g_type_count >= g_type_cap) {
        int newCap = g_type_cap == 0 ? 1024 : g_type_cap * 2;
        g_types = (CXType *)realloc(g_types, (size_t)newCap * sizeof(CXType));
        g_type_cap = newCap;
    }
    int id = g_type_count++;
    g_types[id] = t;
    return id;
}

static char *cxStringDup(CXString s) {
    const char *cstr = clang_getCString(s);
    char *out = cstr ? strdup(cstr) : strdup("");
    clang_disposeString(s);
    return out;
}

int gen_getTranslationUnitCursor(CXTranslationUnit tu) {
    return pushCursor(clang_getTranslationUnitCursor(tu));
}

int gen_cursorIsFromMainFile(int cid) {
    return clang_Location_isFromMainFile(clang_getCursorLocation(g_cursors[cid]));
}

int gen_cursorKind(int cid) {
    return (int)clang_getCursorKind(g_cursors[cid]);
}

char *gen_cursorSpelling(int cid) {
    return cxStringDup(clang_getCursorSpelling(g_cursors[cid]));
}

long long gen_cursorEnumValue(int cid) {
    return clang_getEnumConstantDeclValue(g_cursors[cid]);
}

int gen_cursorNumArgs(int cid) {
    return clang_Cursor_getNumArguments(g_cursors[cid]);
}

int gen_cursorArg(int cid, int idx) {
    return pushCursor(clang_Cursor_getArgument(g_cursors[cid], (unsigned)idx));
}

int gen_cursorResultType(int cid) {
    return pushType(clang_getCursorResultType(g_cursors[cid]));
}

int gen_cursorType(int cid) {
    return pushType(clang_getCursorType(g_cursors[cid]));
}

int gen_cursorTypedefUnderlyingType(int cid) {
    return pushType(clang_getTypedefDeclUnderlyingType(g_cursors[cid]));
}

int gen_typeKind(int tid) {
    return (int)g_types[tid].kind;
}

int gen_typePointee(int tid) {
    return pushType(clang_getPointeeType(g_types[tid]));
}

int gen_typeResult(int tid) {
    return pushType(clang_getResultType(g_types[tid]));
}

int gen_typeNumArgs(int tid) {
    return clang_getNumArgTypes(g_types[tid]);
}

int gen_typeArg(int tid, int idx) {
    return pushType(clang_getArgType(g_types[tid], (unsigned)idx));
}

int gen_typeCanonical(int tid) {
    return pushType(clang_getCanonicalType(g_types[tid]));
}

char *gen_typeSpelling(int tid) {
    return cxStringDup(clang_getTypeSpelling(g_types[tid]));
}

int goVisitCursor(int cursorId);
int goVisitCursorEnum(int cursorId);
int goVisitCursorStruct(int cursorId);
int goVisitCallbackParams(int cursorId);

static enum CXChildVisitResult visitCursor(CXCursor cursor, CXCursor parent, CXClientData client_data) {
    (void)parent;
    (void)client_data;
    return (enum CXChildVisitResult)goVisitCursor(pushCursor(cursor));
}

static enum CXChildVisitResult visitCursorEnum(CXCursor cursor, CXCursor parent, CXClientData client_data) {
    (void)parent;
    (void)client_data;
    return (enum CXChildVisitResult)goVisitCursorEnum(pushCursor(cursor));
}

static enum CXChildVisitResult visitCursorStruct(CXCursor cursor, CXCursor parent, CXClientData client_data) {
    (void)parent;
    (void)client_data;
    return (enum CXChildVisitResult)goVisitCursorStruct(pushCursor(cursor));
}

static enum CXChildVisitResult visitCallbackParams(CXCursor cursor, CXCursor parent, CXClientData client_data) {
    (void)parent;
    (void)client_data;
    return (enum CXChildVisitResult)goVisitCallbackParams(pushCursor(cursor));
}

void gen_visitChildren(int cid, int mode) {
    CXCursorVisitor fn = visitCursor;
    if (mode == 1) fn = visitCursorEnum;
    else if (mode == 2) fn = visitCursorStruct;
    else if (mode == 3) fn = visitCallbackParams;
    clang_visitChildren(g_cursors[cid], fn, NULL);
}
