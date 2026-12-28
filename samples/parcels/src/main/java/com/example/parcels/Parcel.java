package com.example.parcels;

import jakarta.persistence.*;

@Entity
@Table(name = "parcels")
public class Parcel {
    @Id
    @GeneratedValue
    private Long id;
    private String code;
    private String address;
    private String state;
    @ManyToOne
    private Courier courier;
}
