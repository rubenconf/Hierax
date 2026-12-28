@Path("boxes")
public class Box {
  private Store store;
  private Map<String, String> cache;

  @GET
  public String get() { cache.get("/not/a/route"); return store.get(); }

  @GET
  @Path("{id}")
  public String get(@PathParam("id") long id) { return store.get(); }
}
