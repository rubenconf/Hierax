-module(tax).
-export([rate/1, exempt/1]).

rate(X) -> round_up(X).

round_up(X) -> X.

exempt(X) -> X.
