(ns shop.tax)

(defn round-up [x] x)

(defn rate [x y] (round-up y))

(defn exempt [x] x)

(defn ^:no-doc other [^String x] (exempt x))
