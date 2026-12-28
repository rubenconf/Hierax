[Route("pears")]
public class PearController : ControllerBase {
    [HttpGet]
    public string Get() { return Find(); }
    private string Find() { return "x"; }
}
