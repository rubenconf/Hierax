@Path("inks")
public class Inks
    extends Base<
        Ink,
        Long> {
  @GET
  public Collection<Ink> all() { return null; }
}
