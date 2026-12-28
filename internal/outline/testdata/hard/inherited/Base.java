public abstract class Base<T extends Item, K> {
  @GET
  public Collection<T> all() { return load(); }

  @DELETE
  @Path("{id}")
  public void drop(@PathParam("id") long id) { }

  protected Collection<T> load() { return null; }
}
