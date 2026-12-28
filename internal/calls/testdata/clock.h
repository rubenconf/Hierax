#pragma once
#include <memory>
namespace app {
/// What the window asks for.
class Orders {
public:
    virtual ~Orders() = default;
    virtual void save() = 0;
};
class Disk {
public:
    explicit Disk(int size);
    void write(const char* text);
    [[nodiscard]] bool full() const { return filled_; }
private:
    void prepare();
    bool filled_{false};
    std::jthread thread_;
};
class Control final : public Orders {
public:
    Control();
    ~Control() override;
    void save() override;
    void check();
private:
    struct Inside;
    std::unique_ptr<Inside> inside_;
};
class Window : public lib::Component {
public:
    explicit Window(Orders& orders);
    void keyPressed(int key) override;
private:
    lib::Button save_;
    Orders& orders_;
};
} // namespace app
