public abstract class Middle<T extends Item> extends Base<T, Long> {
  @POST
  public T add(T one) { return one; }
}
