#include "clock.h"
namespace app {
namespace {
void greet(const Request& r, Control& c) { c.check(); }
} // namespace
struct Control::Inside {
    Disk disk{1};
    lib::Timer clock;
};
Disk::Disk(int size) : thread_([this] { prepare(); }) {}
void Disk::prepare() { std::filesystem::create_directories("x"); }
void Disk::write(const char* text) { fwrite_unlocked(text); /* } is not code { */ }
Control::Control() : inside_(std::make_unique<Inside>()) {
    auto& d = *inside_;
    d.clock.start(100, [this] { check(); });
    server.Get("/greet", wrap(greet));
}
void Control::save() {
    auto& d = *inside_;
    if (!d.disk.full()) {
        d.disk.write(R"(text with " and })");
    }
}
void Control::check() { save(); }
Window::Window(Orders& orders) : orders_(orders) {
    save_.setButtonText(TRANS("Save"));
    save_.onClick = [&orders] { orders.save(); };
}
void Window::keyPressed(int key) { orders_.save(); }
} // namespace app
int main() {
    app::Control control;
    auto window = std::make_unique<app::Window>(control);
    control.check();
}
