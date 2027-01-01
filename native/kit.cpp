// The window's pieces: buttons, boxes and lists in the studio's looks.
#include "app.h"
#include "imgui_internal.h"
#include <atomic>
#include <cstdarg>
const J nothing, noList = J::array(), noObject = J::object();
const J* byId(const J& l, const string& id) { if (l.is_array()) for (auto& x : l) if (str(x, "id") == id) return &x; return nullptr; }
string low(string s) { for (auto& c : s) c = (char)tolower((unsigned char)c); return s; }
bool has(const string& s, const string& p) { return low(s).find(low(p)) != string::npos; }
string format(const char* f, ...) { va_list a, b; va_start(a, f); va_copy(b, a); int n = vsnprintf(nullptr, 0, f, a); string s(n, 0); vsnprintf(&s[0], n + 1, f, b); va_end(a); va_end(b); return s; }
vector<string> split(const string& s, char c) { vector<string> o(1); for (char x : s) if (x == c) o.emplace_back(); else o.back() += x; return o; }
string trim(const string& s) { size_t a = s.find_first_not_of(" \t\r\n"), b = s.find_last_not_of(" \t\r\n"); return a == string::npos ? "" : s.substr(a, b - a + 1); }
string base(const string& p) { size_t i = p.find_last_of("/\\"); return i == string::npos ? p : p.substr(i + 1); }
string esc(const string& s) { string o; for (unsigned char c : s) if (isalnum(c) || strchr("-_.~", c)) o += c; else o += format("%%%02X", c); return o; }

namespace ui {
Look look; float S = 1; ImFont *font, *mono, *bold; int theme = 0;
const Theme themes[4] = {{"studio", "Studio", "Dark and quiet"}, {"aero", "Frutiger Aero", "Glass, sky and water"}, {"night", "Aero Night", "Dark glass under an aurora"}, {"tech", "Abstract Tech", "Steel, grids and orange"}};
static ImVec4 hex(uint32_t c, float a = 1) { return {(c >> 16 & 255) / 255.f, (c >> 8 & 255) / 255.f, (c & 255) / 255.f, a}; }
static ImVec4 mix(ImVec4 a, ImVec4 b, float t) { return {a.x + (b.x - a.x) * t, a.y + (b.y - a.y) * t, a.z + (b.z - a.z) * t, a.w + (b.w - a.w) * t}; }
void setTheme(int i) {
  theme = clampv(i, 0, 3); Look& l = look;
  auto set = [&](std::initializer_list<uint32_t> c, float r, uint32_t t0, uint32_t t1, uint32_t air) { ImVec4* p = &l.bg; for (auto x : c) *p++ = hex(x); l.round = r; l.top0 = hex(t0); l.top1 = hex(t1); l.air = air; };
  // bg panel raise line text dim gold sky bad ok field on onText go goLine goText stop stopText edge
  if (theme == 0) set({0x171a19, 0x1f2322, 0x282d2b, 0x343b38, 0xdbe1dc, 0x8d9791, 0xd9a441, 0x6fb3c9, 0xe0705a, 0x86b56b, 0x141716, 0x3a3323, 0xf3d9a0, 0x2f4427, 0x5f8a48, 0xdcefd2, 0x4a2a23, 0xf6d8cf, 0x56605b}, 5, 0x1f2322, 0x1f2322, 0x7f98a6);
  if (theme == 1) set({0xbfe9fb, 0xe6f6fd, 0xcdebf9, 0x9fd2ea, 0x0c3b57, 0x3f6f88, 0xa85f00, 0x0a84d1, 0xc02b1d, 0x2f8a1e, 0xf9fdff, 0xffd75e, 0x5a3600, 0x9fe05f, 0x4c9a17, 0x123f00, 0xffa48e, 0x4a0c00, 0x3fa9dc}, 9, 0xffffff, 0x9fdaf6, 0x9fdcf7);
  if (theme == 2) set({0x051421, 0x0a2232, 0x14405a, 0x1f566e, 0xdff6ff, 0x8fbccd, 0xffc861, 0x45d0ff, 0xff8d7a, 0x5ee6a4, 0x04101b, 0x128073, 0xeafffa, 0x0d7a4b, 0x6dffbd, 0xffffff, 0xc33b3b, 0xffffff, 0x45d0ff}, 9, 0x1c5068, 0x082433, 0x3d7fa0);
  if (theme == 3) set({0xc3cdd3, 0xd9e0e4, 0xc8d2d8, 0x9fadb6, 0x161f26, 0x4d5d68, 0xb53f00, 0x0058b8, 0xb3121d, 0x1d6f3a, 0xeef2f4, 0xff5a00, 0x160800, 0x161f26, 0x161f26, 0xff8a47, 0xb3121d, 0xffffff, 0x161f26}, 0, 0xeef2f4, 0xc8d2d8, 0xb9c6ce);
  ImGuiStyle s; s.WindowRounding = 0; s.FrameRounding = l.round; s.PopupRounding = std::max(3.f, l.round); s.GrabRounding = l.round; s.ScrollbarRounding = l.round; s.ChildRounding = l.round; s.FrameBorderSize = 1; s.WindowBorderSize = 0; s.ChildBorderSize = 0; s.PopupBorderSize = 1;
  s.FramePadding = {7, 4}; s.ItemSpacing = {6, 5}; s.ItemInnerSpacing = {5, 4}; s.ScrollbarSize = 11; s.WindowPadding = {10, 8}; s.GrabMinSize = 9; s.IndentSpacing = 12; s.DisabledAlpha = .45f;
  ImVec4* c = s.Colors; ImVec4 none(0, 0, 0, 0);
  for (int k = 0; k < ImGuiCol_COUNT; k++) c[k] = l.raise;
  c[ImGuiCol_Text] = l.text; c[ImGuiCol_TextDisabled] = l.dim; c[ImGuiCol_WindowBg] = l.panel; c[ImGuiCol_ChildBg] = none; c[ImGuiCol_PopupBg] = theme == 1 ? hex(0xf6fcff) : l.panel; c[ImGuiCol_Border] = l.line; c[ImGuiCol_BorderShadow] = none;
  c[ImGuiCol_FrameBg] = l.field; c[ImGuiCol_FrameBgHovered] = mix(l.field, l.raise, .5f); c[ImGuiCol_FrameBgActive] = l.field; c[ImGuiCol_ScrollbarBg] = none; c[ImGuiCol_ScrollbarGrab] = l.line; c[ImGuiCol_ScrollbarGrabHovered] = c[ImGuiCol_ScrollbarGrabActive] = l.edge;
  c[ImGuiCol_CheckMark] = l.gold; c[ImGuiCol_SliderGrab] = c[ImGuiCol_SliderGrabActive] = l.gold; c[ImGuiCol_Button] = l.raise; c[ImGuiCol_ButtonHovered] = mix(l.raise, l.edge, .25f); c[ImGuiCol_ButtonActive] = mix(l.raise, l.edge, .45f);
  c[ImGuiCol_Header] = l.on; c[ImGuiCol_HeaderHovered] = l.raise; c[ImGuiCol_HeaderActive] = mix(l.raise, l.edge, .3f); c[ImGuiCol_Separator] = c[ImGuiCol_SeparatorHovered] = c[ImGuiCol_SeparatorActive] = l.line; c[ImGuiCol_TextSelectedBg] = l.sky; c[ImGuiCol_TextSelectedBg].w = .4f; c[ImGuiCol_ModalWindowDimBg] = {0, 0, 0, .55f}; c[ImGuiCol_NavCursor] = l.sky; c[ImGuiCol_InputTextCursor] = l.text; c[ImGuiCol_DragDropTarget] = l.gold;
  s.ScaleAllSizes(S); s.FontScaleDpi = S; s.FontSizeBase = 14.5f; ImGui::GetStyle() = s;
}
bool button(const string& label, int kind, bool on, const string& t, float w) {
  ImVec4 b = look.raise, f = look.text, l = look.line;
  if (kind == ON) { b = look.on; f = look.onText; l = look.gold; } if (kind == GO) { b = look.go; f = look.goText; l = look.goLine; } if (kind == STOP) { b = look.stop; f = look.stopText; l = look.bad; } if (kind == QUIET) { b = l = ImVec4(0, 0, 0, 0); f = look.dim; }
  ImGui::PushStyleColor(ImGuiCol_Button, b); ImGui::PushStyleColor(ImGuiCol_Text, f); ImGui::PushStyleColor(ImGuiCol_Border, l); ImGui::PushStyleColor(ImGuiCol_ButtonHovered, kind == QUIET ? look.raise : mix(b, look.edge, .25f)); ImGui::PushStyleColor(ImGuiCol_ButtonActive, mix(b, look.edge, .45f));
  ImGui::BeginDisabled(!on); bool hit = ImGui::Button(label.c_str(), {w, 0});
  if ((theme == 1 || theme == 2) && kind != QUIET) { ImVec2 a = ImGui::GetItemRectMin(), z = ImGui::GetItemRectMax(); float m = a.y + (z.y - a.y) * .5f; float q = look.round * S * .6f; ImU32 c = IM_COL32(255, 255, 255, theme == 1 ? 130 : 34), n = IM_COL32(255, 255, 255, 0); ImGui::GetWindowDrawList()->AddRectFilledMultiColor({a.x + q, a.y + 1}, {z.x - q, m}, c, c, n, n); }
  ImGui::EndDisabled(); ImGui::PopStyleColor(5); if (!t.empty()) tip(t); return hit;
}
void tip(const string& t) { if (!t.empty() && ImGui::IsItemHovered(ImGuiHoveredFlags_DelayNormal | ImGuiHoveredFlags_AllowWhenDisabled)) { ImGui::BeginTooltip(); ImGui::PushTextWrapPos(380 * S); ImGui::TextUnformatted(t.c_str()); ImGui::PopTextWrapPos(); ImGui::EndTooltip(); } }
void tint(const string& t, ImVec4 c) { ImGui::PushStyleColor(ImGuiCol_Text, c); text(t); ImGui::PopStyleColor(); }
void text(const string& t) { ImGui::PushTextWrapPos(0); ImGui::TextUnformatted(t.c_str(), t.c_str() + t.size()); ImGui::PopTextWrapPos(); }
void dim(const string& t, bool wrap) { ImGui::PushStyleColor(ImGuiCol_Text, look.dim); if (wrap) text(t); else ImGui::TextUnformatted(t.c_str()); ImGui::PopStyleColor(); }
void monoText(const string& t) { ImGui::PushFont(mono, 0); text(t); ImGui::PopFont(); }
void title(const string& t) { ImGui::PushFont(bold, 0); ImGui::TextUnformatted(theme == 3 ? [&] { string u = t; for (auto& c : u) c = (char)toupper((unsigned char)c); return u; }().c_str() : t.c_str()); ImGui::PopFont(); }
void dots(const string& t, float w) { ImVec2 p = ImGui::GetCursorScreenPos(), z(p.x + w, p.y + ImGui::GetTextLineHeight()); ImGui::RenderTextEllipsis(ImGui::GetWindowDrawList(), p, z, z.x, t.c_str(), nullptr, nullptr); ImGui::Dummy({w, ImGui::GetTextLineHeight()}); }
bool sect(const string& t) { ImGui::PushID(t.c_str()); ImGui::Dummy({0, 3 * S}); if (!t.empty()) { title(t); ImGui::Dummy({0, 1}); } return true; }
void endSect() { ImGui::Dummy({0, 4 * S}); ImVec2 p = ImGui::GetCursorScreenPos(); float x = ImGui::GetWindowPos().x; ImGui::GetWindowDrawList()->AddLine({x, p.y}, {x + ImGui::GetWindowWidth(), p.y}, col(look.line)); ImGui::Dummy({0, 1}); ImGui::PopID(); }
void flow(const string& n, float g, float x) { float w = ImGui::CalcTextSize(n.c_str(), nullptr, true).x + 2 * ImGui::GetStyle().FramePadding.x + x * S; ImVec2 z = ImGui::GetItemRectMax(); if (z.x + g * S + w < ImGui::GetWindowPos().x + ImGui::GetWindowWidth() - (ImGui::GetScrollMaxY() > 0 ? 14 * S : 2)) ImGui::SameLine(0, g * S); }
void same(float g) { ImGui::SameLine(0, g * S); }
void field(const string& l, float w) { if (!w) w = std::min(112 * S, ImGui::GetContentRegionAvail().x * .4f); float x = ImGui::GetCursorPosX(); ImVec2 p = ImGui::GetCursorScreenPos(); float fy = ImGui::GetStyle().FramePadding.y; ImGui::PushStyleColor(ImGuiCol_Text, look.dim); ImGui::RenderTextEllipsis(ImGui::GetWindowDrawList(), {p.x, p.y + fy}, {p.x + w - 6 * S, p.y + fy + ImGui::GetTextLineHeight()}, p.x + w - 6 * S, l.c_str(), nullptr, nullptr); ImGui::PopStyleColor(); ImGui::Dummy({w - 6 * S, ImGui::GetFrameHeight()}); if (ImGui::CalcTextSize(l.c_str()).x > w - 6 * S) tip(l); ImGui::SameLine(x + w); ImGui::SetNextItemWidth(-1); }

// What is being typed stays as typed until the change it made has come back.
struct Held { string text; double number = 0; bool on = false; double until = 0; int rev = 0; }; static unordered_map<ImGuiID, Held> held;
static int grow(ImGuiInputTextCallbackData* d) { if (d->EventFlag == ImGuiInputTextFlags_CallbackResize) { string* s = (string*)d->UserData; s->resize(d->BufTextLen); d->Buf = &(*s)[0]; } return 0; }
static bool kept(Held& h) { return h.on || (ImGui::GetTime() < h.until && app.rev == h.rev); }
static void settle(Held& h) { h.on = false; h.until = ImGui::GetTime() + 1.5; h.rev = app.rev; }
bool live(const char* id, string& v, const string& hint, float w) { ImGui::SetNextItemWidth(w); return ImGui::InputTextWithHint(id, hint.c_str(), &v[0], v.capacity() + 1, ImGuiInputTextFlags_CallbackResize, grow, &v); }
optional<string> input(const char* id, const string& now, const string& hint, float w) {
  Held& h = held[ImGui::GetID(id)]; if (!kept(h)) h.text = now; ImGui::SetNextItemWidth(w);
  bool enter = ImGui::InputTextWithHint(id, hint.c_str(), &h.text[0], h.text.capacity() + 1, ImGuiInputTextFlags_CallbackResize | ImGuiInputTextFlags_EnterReturnsTrue, grow, &h.text); h.on = ImGui::IsItemActive();
  if (enter || ImGui::IsItemDeactivatedAfterEdit()) { if (h.text != now) { settle(h); return h.text; } } return {};
}
optional<string> area(const char* id, const string& now, int rows, bool code, float H) {
  Held& h = held[ImGui::GetID(id)]; if (!kept(h)) h.text = now; if (code) ImGui::PushFont(mono, 0);
  ImGui::InputTextMultiline(id, &h.text[0], h.text.capacity() + 1, {-1, H ? H : rows * ImGui::GetTextLineHeight() + 10 * S}, ImGuiInputTextFlags_CallbackResize | (code ? ImGuiInputTextFlags_AllowTabInput : ImGuiInputTextFlags_WordWrap), grow, &h.text); h.on = ImGui::IsItemActive();
  bool d = ImGui::IsItemDeactivatedAfterEdit(); if (code) ImGui::PopFont(); if (d && h.text != now) { settle(h); return h.text; } return {};
}
optional<double> num(const char* id, double now, double step, double lo, double hi, float w, const char* fmt) {
  Held& h = held[ImGui::GetID(id)]; if (!kept(h)) h.number = now; ImGui::SetNextItemWidth(w); ImGui::PushFont(mono, 0);
  string f = fmt ? fmt : ""; if (f.empty()) { double v = h.number; int n = 0; while (n < 3 && std::abs(v - std::round(v * pow(10, n)) / pow(10, n)) > 5e-5) n++; f = format("%%.%df", n); }
  ImGui::DragScalar(id, ImGuiDataType_Double, &h.number, (float)step, &lo, &hi, f.c_str(), ImGuiSliderFlags_AlwaysClamp | ImGuiSliderFlags_NoRoundToFormat); h.on = ImGui::IsItemActive(); bool d = ImGui::IsItemDeactivatedAfterEdit(); ImGui::PopFont();
  if (ImGui::IsItemHovered()) ImGui::SetMouseCursor(ImGuiMouseCursor_ResizeEW);
  if (d) { double v = step >= 1 ? std::round(h.number * 1e4) / 1e4 : std::round(h.number * 1e4) / 1e4; if (v != now) { h.number = v; settle(h); return v; } } return {};
}
optional<double> slide(const char* id, double now, double lo, double hi, double step, float w, double* see) {
  Held& h = held[ImGui::GetID(id)]; if (!kept(h)) h.number = now; ImGui::SetNextItemWidth(w); int n = step >= 1 ? 0 : step >= .1 ? 1 : 2;
  ImGui::SliderScalar(id, ImGuiDataType_Double, &h.number, &lo, &hi, format("%%.%df", n).c_str()); h.number = std::round(h.number / step) * step; h.on = ImGui::IsItemActive(); if (see) *see = h.number;
  if (ImGui::IsItemDeactivatedAfterEdit() && std::abs(h.number - now) > 1e-9) { settle(h); return h.number; } return {};
}
optional<J> v3(const char* id, const J& now, double step, double lo) {
  V3 v = vec(now); J o = now.is_array() && now.size() == 3 ? now : arr(v); optional<J> out; ImGui::PushID(id); float a = ImGui::GetContentRegionAvail().x, g = 4 * S, w = (a - 2 * g) / 3; static const ImU32 C[3] = {IM_COL32(184, 87, 74, 255), IM_COL32(111, 154, 69, 255), IM_COL32(79, 130, 173, 255)};
  for (int i = 0; i < 3; i++) { if (i) ImGui::SameLine(0, g); ImGui::PushID(i); if (auto n = num("##v", o[i].get<double>(), step, lo, 1e9, w)) { J x = o; x[i] = *n; out = x; } ImVec2 p = ImGui::GetItemRectMin(), q = ImGui::GetItemRectMax(); ImGui::GetWindowDrawList()->AddRectFilled(p, {p.x + 2 * S, q.y}, C[i]); ImGui::PopID(); }
  ImGui::PopID(); return out;
}
optional<bool> check(const string& l, bool now, const string& t) { Held& h = held[ImGui::GetID(l.c_str())]; if (!kept(h)) h.number = now; bool v = h.number != 0; ImGui::PushStyleVar(ImGuiStyleVar_FramePadding, ImVec2(2 * S, 2 * S)); bool c = ImGui::Checkbox(l.c_str(), &v); ImGui::PopStyleVar(); if (!t.empty()) tip(t); if (c) { h.number = v; settle(h); return v; } return {}; }
Names names(std::initializer_list<const char*> l) { Names n; for (auto x : l) n.push_back({x, x}); return n; }
Names named(const J& l, const char* none) { Names n; if (none) n.push_back({"", none}); for (auto& x : l) n.push_back({str(x, "id"), str(x, "name")}); return n; }
optional<string> pick(const char* id, const Names& l, const string& now, float w) {
  optional<string> out; string show = now; for (auto& [k, n] : l) if (k == now) show = n; ImGui::SetNextItemWidth(w);
  if (ImGui::BeginCombo(id, show.c_str(), ImGuiComboFlags_HeightLarge)) { for (size_t i = 0; i < l.size(); i++) { ImGui::PushID((int)i); bool on = l[i].first == now; if (ImGui::Selectable(l[i].second.empty() ? " " : l[i].second.c_str(), on) && !on) out = l[i].first; if (on && ImGui::IsWindowAppearing()) ImGui::SetScrollHereY(); ImGui::PopID(); } ImGui::EndCombo(); }
  return out;
}
optional<string> color(const char* id, const string& now) {
  Held& h = held[ImGui::GetID(id)]; if (!kept(h)) h.text = now; unsigned v = 0; sscanf(h.text.c_str(), "#%x", &v); ImVec4 c = hex(v); ImGui::PushID(id); optional<string> out;
  if (ImGui::ColorButton("##b", c, ImGuiColorEditFlags_NoTooltip | ImGuiColorEditFlags_NoDragDrop, {44 * S, ImGui::GetFrameHeight()})) ImGui::OpenPopup("##p");
  if (ImGui::BeginPopup("##p")) { h.on = true; if (ImGui::ColorPicker3("##c", &c.x, ImGuiColorEditFlags_NoSidePreview | ImGuiColorEditFlags_DisplayHex)) h.text = format("#%02x%02x%02x", (int)lround(c.x * 255), (int)lround(c.y * 255), (int)lround(c.z * 255)); ImGui::EndPopup(); }
  else if (h.on) { settle(h); if (low(h.text) != low(now)) out = h.text; }
  ImGui::PopID(); return out;
}
bool row(const char* id, const string& l, bool on, const string& right, int indent, bool faint, ImVec4 tag, const char* letter) {
  ImGui::PushID(id); float H = ImGui::GetTextLineHeight() + 6 * S, W = ImGui::GetContentRegionAvail().x; ImVec2 p = ImGui::GetCursorScreenPos(); ImGui::SetNextItemAllowOverlap(); bool hit = ImGui::InvisibleButton("##r", {std::max(W, 1.f), H});
  ImDrawList* d = ImGui::GetWindowDrawList(); if (ImGui::IsRectVisible(p, {p.x + W, p.y + H})) {
    if (on) { d->AddRectFilled(p, {p.x + W, p.y + H}, col(look.on), look.round * .6f * S); d->AddRectFilled(p, {p.x + 2 * S, p.y + H}, col(look.gold)); } else if (ImGui::IsItemHovered()) d->AddRectFilled(p, {p.x + W, p.y + H}, col(look.raise), look.round * .6f * S);
    float x = p.x + (8 + indent * 13) * S, y = p.y + 3 * S; if (tag.w > 0) { float k = 15 * S, t = p.y + (H - k) / 2; d->AddRectFilled({x, t}, {x + k, t + k}, col(tag, faint ? .5f : 1), 3 * S); if (letter) { ImVec2 z = ImGui::CalcTextSize(letter); d->AddText(ImGui::GetFont(), 11 * S, {x + (k - z.x * 11 * S / ImGui::GetFontSize()) / 2, t + 1.5f * S}, IM_COL32(18, 32, 31, 255), letter); } x += k + 6 * S; }
    float rw = right.empty() ? 0 : ImGui::CalcTextSize(right.c_str()).x + 10 * S; ImGui::PushStyleColor(ImGuiCol_Text, on ? look.onText : faint ? look.dim : look.text); ImGui::RenderTextEllipsis(d, {x, y}, {p.x + W - rw, y + H}, p.x + W - rw, l.c_str(), nullptr, nullptr); ImGui::PopStyleColor(); if (rw) d->AddText({p.x + W - rw + 2 * S, y}, col(look.dim), right.c_str()); }
  ImGui::PopID(); return hit;
}
bool begin(const char* id, float w, float h, bool pad) { ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, ImVec2(pad ? 8 * S : 0, pad ? 6 * S : 0)); bool b = ImGui::BeginChild(id, {w, h}, pad ? ImGuiChildFlags_Borders | ImGuiChildFlags_AlwaysUseWindowPadding : 0); ImGui::PopStyleVar(); return b; }
void end() { ImGui::EndChild(); }
void picture(const string& url, float w, float h, bool cover) {
  ImVec2 z(0, 0), p = ImGui::GetCursorScreenPos(); ImTextureID t = url.empty() ? 0 : image(url, &z); ImDrawList* d = ImGui::GetWindowDrawList(); ImGui::Dummy({w, h}); if (!ImGui::IsItemVisible()) return;
  if (!t) { d->AddRectFilled(p, {p.x + w, p.y + h}, col(look.field), 4 * S); return; } float a = w / h, b = z.x / std::max(1.f, z.y); ImVec2 u0(0, 0), u1(1, 1), q0 = p, q1(p.x + w, p.y + h);
  if (cover) { if (b > a) { float k = a / b; u0.x = (1 - k) / 2; u1.x = (1 + k) / 2; } else { float k = b / a; u0.y = (1 - k) / 2; u1.y = (1 + k) / 2; } } else { if (b > a) { float k = w / b; q0.y += (h - k) / 2; q1.y = q0.y + k; } else { float k = h * b; q0.x += (w - k) / 2; q1.x = q0.x + k; } }
  d->AddImageRounded(ImTextureRef(t), q0, q1, u0, u1, IM_COL32_WHITE, 4 * S);
}
void copy(const string& t) { ImGui::SetClipboardText(t.c_str()); toast("Copied."); }

// ---- windows over the window ----
struct Dlg { string title, sub, ok; function<void()> body; function<bool()> done; float w; bool opened = false; }; static vector<std::shared_ptr<Dlg>> dlgs; static bool shut;
void dialog(const string& t, const string& s, function<void()> b, const string& ok, function<bool()> d, float w) { dlgs.push_back(std::make_shared<Dlg>(Dlg{t, s, ok, b, d, w})); }
void closeDialog() { shut = true; } bool dialogOpen() { return !dlgs.empty(); }
void ask(const string& t, const string& s, function<void()> y, const char* w) { dialog(t, s, {}, w, [y] { y(); return true; }, 420); }
void prompt(const string& t, const string& now, function<void(string)> d) { auto v = std::make_shared<string>(now); dialog(t, "", [v] { if (ImGui::IsWindowAppearing()) ImGui::SetKeyboardFocusHere(); live("##v", *v); }, "OK", [v, d] { if (trim(*v).empty()) return false; d(trim(*v)); return true; }, 420); }
static void one(size_t i) {
  if (i >= dlgs.size()) return; auto d = dlgs[i]; string id = d->title + "###dlg" + std::to_string(i); if (!d->opened) { ImGui::OpenPopup(id.c_str()); d->opened = true; }
  ImVec2 v = ImGui::GetMainViewport()->Size; ImGui::SetNextWindowPos({v.x / 2, v.y / 2}, ImGuiCond_Always, {.5f, .5f}); ImGui::SetNextWindowSizeConstraints({std::min(d->w * S, v.x * .94f), 0}, {std::min(d->w * S, v.x * .94f), v.y * .88f}); ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, ImVec2(18 * S, 14 * S)); ImGui::PushStyleVar(ImGuiStyleVar_WindowRounding, 9 * S);
  bool keep = true, gone = false;
  if (ImGui::BeginPopupModal(id.c_str(), &keep, ImGuiWindowFlags_AlwaysAutoResize | ImGuiWindowFlags_NoTitleBar | ImGuiWindowFlags_NoMove)) {
    ImGui::PushFont(bold, 18); text(d->title); ImGui::PopFont(); if (!d->sub.empty()) dim(d->sub); ImGui::Dummy({0, 4 * S}); if (d->body) d->body(); ImGui::Dummy({0, 6 * S});
    float w = ImGui::CalcTextSize("Cancel").x + 30 * S + (d->ok.empty() ? 0 : ImGui::CalcTextSize(d->ok.c_str()).x + 30 * S); ImGui::SetCursorPosX(std::max(0.f, ImGui::GetWindowWidth() - w - 18 * S));
    if (button("Cancel") || (ImGui::IsKeyPressed(ImGuiKey_Escape, false) && i + 1 == dlgs.size())) gone = true; if (!d->ok.empty()) { same(); bool enter = ImGui::IsKeyPressed(ImGuiKey_Enter, false) && !ImGui::IsAnyItemActive() && i + 1 == dlgs.size(); if (button(d->ok, ON) || enter) if (!d->done || d->done()) gone = true; }
    if (shut) { gone = true; shut = false; } if (gone) ImGui::CloseCurrentPopup(); one(i + 1); ImGui::EndPopup();
  } else if (!keep) gone = true;
  ImGui::PopStyleVar(2); if (gone) { auto k = std::find(dlgs.begin(), dlgs.end(), d); if (k != dlgs.end()) dlgs.erase(k); for (size_t j = i; j < dlgs.size(); j++) dlgs[j]->opened = false; }
}
void drawDialogs() { one(0); }
struct T { string text, kind; double until; }; static vector<T> toasts;
void drawToasts() {
  double t = ImGui::GetTime(); toasts.erase(std::remove_if(toasts.begin(), toasts.end(), [&](T& x) { return t > x.until; }), toasts.end()); ImVec2 v = ImGui::GetMainViewport()->Size; float y = v.y - 40 * S;
  for (int i = (int)toasts.size() - 1; i >= 0; i--) { T& x = toasts[i]; ImGui::SetNextWindowPos({v.x - 14 * S, y}, ImGuiCond_Always, {1, 1}); ImGui::SetNextWindowSizeConstraints({160 * S, 0}, {430 * S, 400 * S}); ImGui::PushStyleColor(ImGuiCol_WindowBg, look.raise); ImGui::PushStyleVar(ImGuiStyleVar_WindowBorderSize, 1); ImGui::Begin(("##toast" + std::to_string(i)).c_str(), nullptr, ImGuiWindowFlags_NoDecoration | ImGuiWindowFlags_AlwaysAutoResize | ImGuiWindowFlags_NoFocusOnAppearing | ImGuiWindowFlags_NoNav | ImGuiWindowFlags_NoSavedSettings);
    ImVec2 p = ImGui::GetWindowPos(), z = ImGui::GetWindowSize(); ImGui::GetWindowDrawList()->AddRectFilled(p, {p.x + 3 * S, p.y + z.y}, col(x.kind == "bad" ? look.bad : x.kind == "warn" ? look.gold : look.sky)); ImGui::PushTextWrapPos(400 * S); ImGui::TextUnformatted(x.text.c_str()); ImGui::PopTextWrapPos(); if (ImGui::IsWindowHovered() && ImGui::IsMouseClicked(0)) x.until = 0; ImGui::BringWindowToDisplayFront(ImGui::GetCurrentWindow()); ImGui::End(); ImGui::PopStyleVar(); ImGui::PopStyleColor(); y -= z.y + 7 * S; }
}

// ---- one of the game's names ----
struct Names_ { bool asked = false, came = false; vector<std::array<string, 3>> l; }; static map<string, Names_> lists; // id, name, group
static Names_& all(const string& kind) {
  Names_& n = lists[kind]; if (n.asked) return n; n.asked = true;
  auto got = [kind](J r, bool ok) { Names_& n = lists[kind]; n.came = true; if (!ok) { n.asked = false; return; }
    if (kind == "maps") { for (auto& m : list(r, "maps")) n.l.push_back({str(m, "name"), str(m, "displayName"), ""}); return; }
    for (auto& i : list(r, "items")) n.l.push_back({str(i, "name"), str(i, "displayName"), str(i, "category", str(i, "folder"))}); };
  if (kind == "maps") op("map_list", J::object(), got); else op("asset_search", {{"type", kind}, {"limit", 20000}}, got); return n;
}
static bool hit(const std::array<string, 3>& x, const vector<string>& q) { string s = low(x[0] + " " + x[1]); for (auto& w : q) if (!w.empty() && s.find(w) == string::npos) return false; return true; }
static vector<string> words(string q) { for (auto& c : q) if (c == '_') c = ' '; return split(low(q), ' '); }
static string chosenId; static optional<string> chosenWhat;
optional<string> choose(const char* id, const string& kind, const string& now, const string& hint, float w) {
  ImGui::PushID(id); optional<string> out; static string q; string me = std::to_string(ImGui::GetID("x")); if (chosenWhat && chosenId == me) { out = chosenWhat; chosenWhat.reset(); }
  float b = ImGui::GetFrameHeight(), W = w > 0 ? w : ImGui::GetContentRegionAvail().x + (w < -1 ? w : 0); string show = now; if (!now.empty()) for (auto& x : lists[kind].l) if (x[0] == now && !x[1].empty()) show = x[1];
  ImGui::PushStyleColor(ImGuiCol_Button, look.field); ImGui::PushStyleVar(ImGuiStyleVar_ButtonTextAlign, ImVec2(0, .5f)); if (now.empty()) ImGui::PushStyleColor(ImGuiCol_Text, look.dim); bool open = ImGui::Button((show.empty() ? (hint.empty() ? "Choose" : hint) : show).c_str(), {W - b - 3 * S, 0}); if (now.empty()) ImGui::PopStyleColor(); ImGui::PopStyleVar(); ImGui::PopStyleColor(); tip(now); ImVec2 at(ImGui::GetItemRectMin().x, ImGui::GetItemRectMax().y + 2);
  ImGui::SameLine(0, 3 * S); if (ImGui::Button("...", {b, 0})) {
    auto find = std::make_shared<string>(), group = std::make_shared<string>(), sel = std::make_shared<string>(now);
    dialog("Choose one of the game's " + kind, "", [=] { auto& n = all(kind); if (ImGui::IsWindowAppearing()) ImGui::SetKeyboardFocusHere(); live("##q", *find, "Search"); auto qs = words(*find); map<string, int> by; vector<const std::array<string, 3>*> l; for (auto& x : n.l) if (hit(x, qs)) { by[x[2]]++; if (group->empty() || x[2] == *group) l.push_back(&x); }
      if (!n.came) { dim("Reading the game's list..."); return; } float H = ImGui::GetMainViewport()->Size.y * .55f; begin("g", 190 * S, H); if (button("All  " + std::to_string(n.l.size()), group->empty() ? ON : QUIET)) group->clear(); for (auto& [g, c] : by) if (!g.empty() && button(g + "  " + std::to_string(c), g == *group ? ON : QUIET)) *group = g; end(); same(10); begin("l", 0, H); ImGuiListClipper c; c.Begin((int)l.size()); while (c.Step()) for (int i = c.DisplayStart; i < c.DisplayEnd; i++) { auto& x = *l[i]; if (row(x[0].c_str(), x[1].empty() ? x[0] : x[1], x[0] == *sel, x[1].empty() ? "" : x[0])) *sel = x[0]; if (ImGui::IsItemHovered() && ImGui::IsMouseDoubleClicked(0)) { chosenId = me; chosenWhat = *sel; closeDialog(); } } end(); monoText(*sel); },
      "Use this", [=] { if (sel->empty()) return false; chosenId = me; chosenWhat = *sel; return true; }, 900);
  } tip("The full list");
  if (open) { q.clear(); ImGui::OpenPopup("##list"); } ImGui::SetNextWindowPos(at, ImGuiCond_Appearing);
  if (ImGui::BeginPopup("##list")) { auto& n = all(kind); if (ImGui::IsWindowAppearing()) ImGui::SetKeyboardFocusHere(); ImGui::SetNextItemWidth(std::max(W, 360 * S)); bool enter = ImGui::InputTextWithHint("##q", "Type to search", &q[0], q.capacity() + 1, ImGuiInputTextFlags_CallbackResize | ImGuiInputTextFlags_EnterReturnsTrue, grow, &q); auto qs = words(q); int shown = 0, more = 0; string first;
    begin("l", std::max(W, 360 * S), 260 * S); if (!n.came) dim("Reading the game's list..."); for (auto& x : n.l) if (hit(x, qs)) { if (shown++ >= 120) { more++; continue; } if (first.empty()) first = x[0]; if (row(x[0].c_str(), x[1].empty() ? x[0] : x[1], x[0] == now, x[1].empty() ? "" : x[0])) { if (x[0] != now) out = x[0]; ImGui::CloseCurrentPopup(); } } if (n.came && !shown) dim("Nothing by that name."); if (more) dim(std::to_string(more) + " more: type to narrow it, or open the full list"); end();
    if (enter) { string v = trim(q); if (!first.empty()) v = first; if (!v.empty() && v != now) out = v; ImGui::CloseCurrentPopup(); } ImGui::EndPopup(); }
  ImGui::PopID(); return out;
}
}
void toast(const string& t, const char* k) { ui::toasts.push_back({t, k, ImGui::GetTime() + (k[0] ? 9 : 5)}); if (ui::toasts.size() > 5) ui::toasts.erase(ui::toasts.begin()); }
