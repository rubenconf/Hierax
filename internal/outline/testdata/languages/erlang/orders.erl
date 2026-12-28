-module(orders).
-export([save/1, total/1, check/1, ghost/1]).

%% ghost(1) is only a comment
save(List) ->
    io:format("ghost(1)~n"),
    price(2),
    total(List).

total([]) -> 0;
total(List) ->
    All = lists:map(fun(X) -> price(X) end, List),
    tax:rate(All).

price(X) -> X * 2.

check(X) ->
    case ready(X) of
        true -> tax:exempt(X);
        false -> lists:foreach(fun price/1, [X])
    end.

ready(X) -> price(X) > 0.

ghost(X) -> X.
