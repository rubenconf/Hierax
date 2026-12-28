public class B {
  static final String HELP = """
      @GetMapping("/no5")
      public void fake() { "
      """;
  // @GetMapping("/no6") public void gone() {}
  @GetMapping("/java")
  public char shown() { return '"'; }
  @PostMapping("/java2")
  public void next() { shown(); }
}
