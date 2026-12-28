@RestController
@RequestMapping(
    value =
        "/b"
)
public class B {
  @GetMapping(
      path = "/list"
  )
  public
  List<String>
  all(
      int a,
      int b
  )
  {
    return
        other
            .find(
                a);
  }
  private Other other;
}
