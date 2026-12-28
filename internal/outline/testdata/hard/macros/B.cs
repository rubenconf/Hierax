public class B : ControllerBase {
#if DEBUG
    [HttpGet("/debug")]
    public string Debug() {
#else
    [HttpGet("/release")]
    public string Release() {
#endif
        return Name();
    }
    [HttpPost("/after")]
    public string After() { return Name(); }
    string Name() { return ""; }
}
