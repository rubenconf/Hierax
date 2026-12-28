public class D : ControllerBase {
    [HttpGet("/d")]
    public int OuterD() {
        int Local(int x) { return Deep(x); }
        return Local(1);
    }
    int Deep(int x) { return x; }
}
