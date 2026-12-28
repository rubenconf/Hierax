(ns shop.orders
  (:require [shop.tax :as tax]
            [clojure.string :as str]))

(declare total)

(defn- price [x] (* x 2))

;; (ghost 1) is only a comment
(defn save
  "Not a call: (ghost 1)"
  [items]
  (println "(ghost 1)" (price 2))
  (total items))

(defn total [items]
  (->> items
       (map #(price %))
       (tax/rate 1)))

(defn check
  ([x] (check x 1))
  ([x y]
   (if (ready? x)
     (tax/exempt y)
     '(ghost 1))))

(defn ready? [x] (-> x price))

(defn ghost [x] x)
