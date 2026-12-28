defmodule Shop.Orders do
  alias Shop.Tax

  # ghost(1) is only a comment
  def save(list) do
    IO.puts("ghost(1) and #{price(2)}")
    total list
  end

  def total(list) do
    list |> Enum.map(fn x -> price(x) end) |> Tax.rate()
  end

  defp price(x), do: x * 2

  def check(x) when is_integer(x) do
    if ready?(x) do
      Shop.Tax.exempt(x)
    end
  end

  def ready?(x), do: x |> price

  def ghost(x), do: x
end
