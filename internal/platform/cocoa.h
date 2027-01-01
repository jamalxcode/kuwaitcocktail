#pragma once
#include <stdbool.h>

void kcRun(const char *html, const char *pageJS, const char *rules, const char *rulesID);
void kcTabsMenu(const char *titles, int active);
void kcTabsMenuText(int token);
void kcQuit(void);
void kcSavePath(const char *name, const char *msg, int token);
void kcReveal(const char *path);
void kcBusy(int n);
void kcMark(const char *path);
void kcAnswer(int question, const char *s);
void kcRules(const char *name, const char *ident, const char *rules, int token);
void kcFilm(int tab, bool crop, bool sound, const char *path, int token);
void kcFilmStop(int token);
void kcCapture(int tab, bool on);
void kcConvert(const char *pieces, const char *out, bool sound, int token);
void kcSave(const char *name, const void *data, long n);
void kcEvalUI(int win, const char *js); // 0 is every window
void kcOpenWindow(int win);
void kcCloseWindow(int win);
void kcLoad(int ident, const char *what);
void kcRecord(int token);
void kcRecordStop(int token);
void kcInsets(int win, double top, double right, double bottom, double left);
void kcPopover(int win, double x, double y, double w, double h);
void kcOpenTab(int tab, int container, bool block, bool fraud);
void kcCloseTab(int tab);
void kcShow(int win, const double *views, int n, int front, double gap);
void kcDropContainer(int c);
void kcContainerSites(int c, int token);
void kcRemoveSites(int c, const char *sitesJSON, int token);
void kcCookies(int c, int token);
void kcSetCookies(int c, const char *dropJSON, const char *setJSON, int token);
void kcNavigate(int tab, const char *url);
void kcCommand(int tab, const char *name);
void kcFind(int tab, const char *text, bool backwards);
void kcCall(int tab, int frame, const char *fn, const char *args, int token);
void kcScript(int tab, const char *body, int token);
void kcFrames(int tab, int token);
void kcShot(int tab, int token);
void kcMouse(int tab, double x, double y, int clicks);
void kcPress(double x, double y);
void kcKey(int tab, const char *chars, int code, int mods);
void kcDialog(int tab, bool accept, const char *text);
