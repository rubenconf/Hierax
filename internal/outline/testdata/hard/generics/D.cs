public class D : ControllerBase {
    [HttpGet("/d")]
    public async Task<ActionResult<Dictionary<string, List<int>>>> Listed<T>() where T : class, new() {
        return Turn<Dictionary<string, List<int>>>();
    }
    T Turn<T>() { return default; }
}
