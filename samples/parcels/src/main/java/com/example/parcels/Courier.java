package com.example.parcels;

import jakarta.persistence.*;

@Entity
@Table(name = "couriers")
public class Courier {
    @Id
    @GeneratedValue
    private Long id;
    private String name;
    private String phone;
}
