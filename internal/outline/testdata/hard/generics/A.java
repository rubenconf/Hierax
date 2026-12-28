@RestController
public class A {
  private final Repo<Map<String, List<Long>>> repo = null;

  @GetMapping("/a")
  public <T extends Comparable<? super T>, R> ResponseEntity<Map<String, List<R>>> all(@RequestParam Map<String, List<T>> by) {
    return this.<T, R>turn(by);
  }

  private <T, R> ResponseEntity<Map<String, List<R>>> turn(Map<String, List<T>> by) { return null; }
}
