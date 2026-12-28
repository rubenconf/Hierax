public class E : ControllerBase {
    const string Help = @"[HttpGet(""/no10"")] public void Fake() { ";
    string path = $"{Name("}")}/x";
    [HttpGet("/csharp")]
    public string Seen() { return "{"; }
    static string Name(string a) { return a; }
}
