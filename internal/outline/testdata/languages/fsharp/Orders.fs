module Shop.Orders

open Shop

let ghost x = x

let price x = x * 2

// ghost 1 is only a comment
let total list =
    list |> List.map (fun x -> price x) |> List.sum |> Tax.rate 1

let save list =
    printfn "ghost 1"
    let first = price 2
    total list

let ready x = x |> price

let check x =
    if ready x then
        Tax.rate 1 x
    else
        price (ready x)

type Shelf(length: int) =
    member this.Size() = length + 1

let length x = x

module Assert =
    let equal x = x
