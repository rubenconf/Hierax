module Shop.Tax

let roundUp x = x

let rate x y = roundUp (x + y)

type Card(owner: string) =
    member this.Exempt(x) = this.Half x
    member this.Half(x) = x / 2

[<AutoOpen>]
module Extra =
    let private halve x = x

    [<CompiledName("Twice")>]
    let twice x = halve x

let doubled x = Extra.twice x

let first x =
    let rec loop y = roundUp y
    loop x

let second x : int option =
    let rec loop y = halved y
    loop x

let halved x = x
let option x = x
