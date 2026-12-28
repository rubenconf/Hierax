defmodule Shop.Tax do
  def rate(x) do
    round_up(x)
  end

  defp round_up(x), do: x

  def exempt(x), do: x
end
